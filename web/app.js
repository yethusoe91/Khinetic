const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = s => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

const state = { meta: null, projects: [], floor: [], floorTimer: null, boardFilter: "all", unseen: [] };

const svg = (d, size = 18, w = 2, fill = "none") => `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="${fill}" stroke="${fill === "none" ? "currentColor" : "none"}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const ICON = {
  snow: '<path d="M12 2v20M3.3 7l17.4 10M20.7 7L3.3 17"/><path d="M9.5 3.5L12 6l2.5-2.5M9.5 20.5L12 18l2.5 2.5M3.2 10.4l3.4-.9-.9-3.4M20.8 13.6l-3.4.9.9 3.4M20.8 10.4l-3.4-.9.9-3.4M3.2 13.6l3.4.9-.9 3.4"/>',
  chevron: '<path d="M9 6l6 6-6 6"/>',
  bell: '<path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
  expand: '<path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/>',
  shrink: '<path d="M4 14h6v6M20 10h-6V4M14 10l7-7M3 21l7-7"/>',
  pin: '<path d="M12 17v5"/><path d="M9 10.8a2 2 0 0 1-1.1 1.8l-1.8.9A2 2 0 0 0 5 15.2v.8a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.8a2 2 0 0 0-1.1-1.8l-1.8-.9a2 2 0 0 1-1.1-1.8V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>',
  wait: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  clip: '<path d="M21 11.5l-8.6 8.6a5 5 0 0 1-7.1-7.1l8.6-8.6a3.3 3.3 0 0 1 4.7 4.7l-8.6 8.6a1.7 1.7 0 0 1-2.4-2.4l7.9-7.9"/>',
  lead: '<circle cx="12" cy="12" r="9"/><path d="M15.5 8.5l-2 5-5 2 2-5z"/>',
  pm: '<rect x="5" y="4" width="14" height="17" rx="2"/><path d="M9 9h6M9 13h6M9 17h3"/>',
  qa: '<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>',
  qapm: '<path d="M9 3h6M10 3v6l-5 9a2 2 0 0 0 1.8 3h10.4a2 2 0 0 0 1.8-3l-5-9V3"/><path d="M7.5 15h9"/>',
  dev: '<path d="M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 4l-3 16"/>',
  helper: '<path d="M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>',
  chat: '<path d="M4 5h16v11H9l-5 4z"/>',
  bubble: '<path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12z"/>',
  play: '<path d="M7 4l13 8-13 8z"/>',
  search: '<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>',
  sprout: '<path d="M12 21v-8"/><path d="M12 13c0-4 3-6 7-6 0 4-3 6-7 6z"/><path d="M12 15c0-3-2-5-6-5 0 3 2 5 6 5z"/>',
  out: '<path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18"/>',
  plusbox: '<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M12 8v8M8 12h8"/>',
  lines: '<path d="M4 6h16M4 12h16M4 18h10"/>',
  brain: '<path d="M9 4a3 3 0 0 0-3 3 3 3 0 0 0-2 5 3 3 0 0 0 2 5 3 3 0 0 0 3 3h0a3 3 0 0 0 3-3V7a3 3 0 0 0-3-3z"/><path d="M15 4a3 3 0 0 1 3 3 3 3 0 0 1 2 5 3 3 0 0 1-2 5 3 3 0 0 1-3 3h0a3 3 0 0 1-3-3"/>',
  puzzle: '<path d="M14 3l7 7-7 7"/><path d="M3 10h18"/>',
  floor: '<rect x="3" y="3" width="7" height="7" rx="2"/><rect x="14" y="3" width="7" height="7" rx="2"/><rect x="3" y="14" width="7" height="7" rx="2"/><rect x="14" y="14" width="7" height="7" rx="2"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  dots: '<circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>',
  retry: '<path d="M4 12a8 8 0 1 0 2.3-5.6"/><path d="M4 4v4h4"/>',
  down: '<path d="M12 5v14M5 12l7 7 7-7"/>',
  camera: '<path d="M4 8h3l2-3h6l2 3h3v11H4z"/><circle cx="12" cy="13" r="3.5"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  warn: '<path d="M12 3l9 16H3z"/><path d="M12 10v4M12 17v.5"/>',
  doc: '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 16h6"/>',
  download: '<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>',
  open: '<path d="M14 4h6v6M20 4l-9 9M18 14v6H4V6h6"/>',
  folder: '<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  filter: '<path d="M4 5h16l-6 8v6l-4-1v-5z"/>',
  check: '<path d="M5 12l5 5 9-10"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  panel: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16"/><path d="M15 10l-2 2 2 2"/>',
  board: '<rect x="3" y="4" width="5" height="16" rx="1.5"/><rect x="10" y="4" width="5" height="11" rx="1.5"/><rect x="17" y="4" width="4" height="7" rx="1.5"/>',
  gear: '<path d="M12.2 2h-.4a2 2 0 0 0-2 2v.2a2 2 0 0 1-1 1.7l-.4.3a2 2 0 0 1-2 0l-.2-.1a2 2 0 0 0-2.7.7l-.2.4a2 2 0 0 0 .7 2.7l.2.1a2 2 0 0 1 1 1.7v.5a2 2 0 0 1-1 1.7l-.2.1a2 2 0 0 0-.7 2.7l.2.4a2 2 0 0 0 2.7.7l.2-.1a2 2 0 0 1 2 0l.4.3a2 2 0 0 1 1 1.7v.2a2 2 0 0 0 2 2h.4a2 2 0 0 0 2-2v-.2a2 2 0 0 1 1-1.7l.4-.3a2 2 0 0 1 2 0l.2.1a2 2 0 0 0 2.7-.7l.2-.4a2 2 0 0 0-.7-2.7l-.2-.1a2 2 0 0 1-1-1.7v-.5a2 2 0 0 1 1-1.7l.2-.1a2 2 0 0 0 .7-2.7l-.2-.4a2 2 0 0 0-2.7-.7l-.2.1a2 2 0 0 1-2 0l-.4-.3a2 2 0 0 1-1-1.7V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
  flower: '<path d="M12 3c2 3 2 6 0 9-2-3-2-6 0-9z"/><path d="M12 12c3-2 6-2 9 0-3 2-6 2-9 0z"/><path d="M12 12c-3-2-6-2-9 0 3 2 6 2 9 0z"/><path d="M12 12v9"/>',
};
const INITIALS = { lead: "LD", pm: "PM", qa: "QA", qapm: "QP", dev: "DV", helper: "HP" };

async function api(method, path, body) {
  const r = await fetch(path, {
    method,
    headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!r.ok) throw new Error((await r.text()).trim() || r.statusText);
  const text = await r.text();
  return text ? JSON.parse(text) : {};
}

function toast(msg, kind = "err", href = "") {
  const t = document.createElement(href ? "a" : "div");
  t.className = "toast " + kind;
  t.setAttribute("role", kind === "err" ? "alert" : "status");
  t.textContent = msg;
  if (href) { t.href = href; t.onclick = () => t.remove(); }
  $("#toasts").appendChild(t);
  setTimeout(() => t.remove(), href ? 8000 : 4000);
}

function ago(iso) {
  const s = (Date.now() - new Date(iso)) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + "m ago";
  if (s < 86400) return Math.floor(s / 3600) + "h ago";
  return Math.floor(s / 86400) + "d ago";
}

function dur(sec) {
  return sec < 60 ? sec + "s" : Math.floor(sec / 60) + "m " + (sec % 60) + "s";
}

function usd(n) {
  if (!n) return "$0";
  return n < 0.01 ? "<$0.01" : "$" + n.toFixed(2);
}

function tokens(n) {
  return n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? Math.round(n / 1e3) + "k" : String(n);
}

const COST_NOTE = "API-equivalent cost reported by Claude Code";

const tokTotal = u => (u.input_tokens || 0) + (u.output_tokens || 0) + (u.cache_read_tokens || 0) + (u.cache_write_tokens || 0);
const tokText = n => `${tokens(n || 0)} tokens`;

function usageTitle(u) {
  return `${tokens(u.input_tokens + u.cache_read_tokens + u.cache_write_tokens)} in · ${tokens(u.output_tokens)} out · ${u.turns} turns\nAbout ${usd(u.cost_usd)} (${COST_NOTE})`;
}

const persona = key => state.meta.personas.find(p => p.key === key) || state.meta.personas[state.meta.personas.length - 1];
const pc = key => "p-" + persona(key).key;
const FACE = '<svg viewBox="0 0 28 28" aria-hidden="true"><ellipse cx="7.6" cy="16.6" rx="2.1" ry="1.3" fill="#FF8FB0" opacity=".5"/><ellipse cx="20.4" cy="16.6" rx="2.1" ry="1.3" fill="#FF8FB0" opacity=".5"/><circle cx="10.5" cy="13" r="1.7" fill="currentColor"/><circle cx="17.5" cy="13" r="1.7" fill="currentColor"/><path d="M11 17.2c1.6 1.4 4.4 1.4 6 0" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>';
const FLOWERS = ["🌷", "🌻", "🌸", "🌼", "🌹", "🪷", "🌺", "🪻", "💐", "🏵️"];
const THEME_ICONS = {
  rose: FLOWERS,
  dusk: ["🌙", "⭐", "🪐", "🌌", "☄️", "🌠", "🔭", "🌑", "✨", "🛸"],
  sage: ["🌿", "🍃", "🌱", "🍀", "🌾", "🪴", "🌵", "🍂", "🌳", "🪵"],
  mist: ["💧", "🌊", "🌀", "❄️", "🧊", "☔", "🌫️", "💎", "🌧️", "🪨"],
  calm: ["☁️", "🍃", "💧", "🌙", "⭐", "✨", "🍵", "🪨", "🌊", "❄️"],
};
const themeIcons = () => THEME_ICONS[document.documentElement.dataset.theme] || FLOWERS;
const isCalm = () => document.documentElement.dataset.theme === "calm";
const iconSkip = i => FLOWERS.includes(i) || themeIcons().includes(i) || (isCalm() && i === "🐞");
const noFlower = e => FLOWERS.includes(e) ? themeIcons()[FLOWERS.indexOf(e)] : e;
const ICON_REST = ["🌵", "🍀", "🍄", "🌙", "⭐", "🔥", "💡", "🐞", "🧪", "📌", "📝", "🚀", "🎯", "🧩", "🛠️", "📊"];
const iconChoices = () => [...themeIcons(), ...ICON_REST.filter(i => !iconSkip(i))];
const chatIcon = (id, agent, cls = "", icon = "") => icon
  ? `<span class="initials flower ${cls} ${pc(agent)}" aria-hidden="true"><i>${esc(noFlower(icon))}</i></span>`
  : `<span class="initials def-ic ${cls} ${pc(agent)}" aria-hidden="true">${svg(ICON.bubble, 16, 1.8)}</span>`;
const projIcon = p => p.emoji ? esc(noFlower(p.emoji)) : svg(ICON.folder, 16);
const projDef = p => p.emoji ? "" : " def-ic";
const initials = (key, cls = "") => `<span class="initials ${cls} ${pc(key)}" aria-hidden="true" data-agent="${INITIALS[persona(key).key] || "AI"}">${FACE}</span>`;

function sideMiniPref() {
  const pref = localStorage.getItem("sidePref");
  return pref ? pref === "mini" : true;
}

function setFocus(sid, on) {
  document.body.classList.toggle("focus", on);
  document.body.classList.toggle("side-mini", on || sideMiniPref());
  const b = $(".focus-btn");
  if (b) {
    b.classList.toggle("on", on);
    b.innerHTML = svg(on ? ICON.shrink : ICON.expand, 16);
    b.title = on ? "Exit focus (⌘.)" : "Focus (⌘.)";
    b.setAttribute("aria-label", on ? "Exit focus mode" : "Focus on this chat");
    b.setAttribute("aria-pressed", String(on));
  }
  try { on ? localStorage.setItem(`focus:${sid}`, "1") : localStorage.removeItem(`focus:${sid}`); } catch {}
}

function decorateBlocks() {
  $$(".msg.assistant:not(.streaming) .body .tbl").forEach(t => {
    if (t.parentElement.classList.contains("blk")) return;
    const box = document.createElement("div");
    box.className = "blk";
    t.before(box);
    box.appendChild(t);
    box.insertAdjacentHTML("beforeend", `<div class="blk-tools"><button type="button" class="icon" data-full title="Open full size" aria-label="Open table full size">${svg(ICON.expand, 14)}</button></div>`);
  });
}

function openFull(box) {
  const diagram = box.classList.contains("mmd");
  const src = diagram ? $(".mmd-svg", box) : $(".tbl", box);
  if (!src) return;
  modal(`<div class="full-head"><h3>${diagram ? "Diagram" : "Table"}</h3>${diagram ? `<button type="button" id="fullCopy">${svg(ICON.copy, 14)}Copy image</button>` : ""}<button type="button" class="icon" data-close aria-label="Close">${svg(ICON.x, 16)}</button></div><div class="full-body body"></div>`, el => {
    $(".full-body", el).appendChild(src.cloneNode(true));
    const c = $("#fullCopy", el);
    if (c) c.onclick = () => copyDiagram(box);
    $("[data-close]", el).focus();
  }, { cls: "full" });
}

function closeModal(result) {
  const m = $("#modal");
  if (m.hidden) return;
  m.hidden = true;
  const card = $(".modal-card", m);
  card.innerHTML = "";
  card.className = "modal-card";
  const done = state.modalDone;
  state.modalDone = null;
  const back = state.modalReturn;
  state.modalReturn = null;
  if (back && document.contains(back)) back.focus();
  if (done) done(result);
}

function modal(html, onMount, opts = {}) {
  const m = $("#modal");
  const card = $(".modal-card", m);
  if (m.hidden) state.modalReturn = document.activeElement;
  else if (state.modalDone) { const d = state.modalDone; state.modalDone = null; d(undefined); }
  card.className = "modal-card" + (opts.cls ? " " + opts.cls : "");
  card.innerHTML = html;
  const h = $("h3", card);
  if (h) { h.id = "modalTitle"; card.setAttribute("aria-labelledby", "modalTitle"); }
  state.modalDone = opts.done || null;
  const token = state.modalToken = {};
  const closeThis = result => { if (state.modalToken === token && !m.hidden) closeModal(result); };
  m.hidden = false;
  m.onclick = e => { if (e.target === m) closeModal(); };
  $$("[data-close]", m).forEach(b => (b.onclick = () => closeModal()));
  onMount && onMount(card, closeThis);
}

function askConfirm({ title, body = "", ok = "OK", danger = false }) {
  return new Promise(resolve => {
    modal(`<form class="form" id="dlg"><h3>${esc(title)}</h3>${body ? `<p>${esc(body)}</p>` : ""}
      <div class="actions"><span class="grow"></span><button type="button" data-close>Cancel</button>
      <button class="${danger ? "danger solid" : "primary"}">${esc(ok)}</button></div></form>`, (el, close) => {
      $("#dlg", el).onsubmit = e => { e.preventDefault(); close(true); };
      $("button:not([data-close])", el).focus();
    }, { cls: "dialog", done: v => resolve(v === true) });
  });
}

function askText({ title, label, value = "", ok = "Save" }) {
  return new Promise(resolve => {
    modal(`<form class="form" id="dlg"><h3>${esc(title)}</h3>
      <label>${esc(label)}<input name="v" required value="${esc(value)}"></label>
      <div class="actions"><span class="grow"></span><button type="button" data-close>Cancel</button><button class="primary">${esc(ok)}</button></div></form>`, (el, close) => {
      const inp = $("[name=v]", el);
      inp.focus();
      inp.select();
      $("#dlg", el).onsubmit = e => { e.preventDefault(); close(inp.value.trim()); };
    }, { cls: "dialog", done: v => resolve(typeof v === "string" && v ? v : null) });
  });
}

function trapFocus(e) {
  const m = $("#modal");
  if (m.hidden || e.key !== "Tab") return;
  const els = $$("a[href], button:not([disabled]), input:not([type=hidden]), select, textarea, [tabindex]:not([tabindex='-1'])", m).filter(x => x.offsetParent !== null);
  if (!els.length) return;
  const first = els[0], last = els[els.length - 1];
  if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
  else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
}

function errorState(el, err, retry) {
  el.innerHTML = `<div class="empty" role="alert"><div class="empty-icon">${svg(ICON.warn, 26)}</div><h3>Something went wrong</h3><p>${esc(err.message || err)}</p><button type="button" class="primary">Try again</button></div>`;
  $("button", el).onclick = retry;
}

async function attempt(fn) {
  try { return await fn(); } catch (err) { toast(err.message); }
}

function liveCount(pid) {
  const r = state.floor.find(x => x.id === pid);
  return r ? r.agents.filter(a => a.state === "working").length : 0;
}

function setHTML(el, html) {
  if (el._html === html) return;
  el._html = html;
  el.innerHTML = html;
}

function drawProjectList() {
  const cur = location.hash.match(/^#\/p\/(\d+)/)?.[1];
  setHTML($("#projectList"), state.projects.map(p => {
    const n = liveCount(p.id);
    const u = state.unseen.filter(r => r.project_id === p.id).length;
    const tip = [p.name, n ? `${n} live` : "", u ? `${u} update${u > 1 ? "s" : ""} to check` : ""].filter(Boolean).join(" · ");
    return `<a href="#/p/${p.id}/overview" class="${cur == p.id ? "on" : ""}" data-pid="${p.id}" title="${esc(tip)}"><span class="p-emo${projDef(p)}" aria-hidden="true">${projIcon(p)}<span class="dot ${n ? "live" : ""}"></span></span><span class="name">${esc(p.name)}</span>${n ? `<span class="live-n">${n} live</span>` : ""}${u ? `<span class="unseen-n" aria-label="${u} unseen">${u}</span>` : ""}</a>`;
  }).join(""));
  drawRecent();
  markUnseenChats();
}

function unseenChat(id) {
  return state.unseen.some(r => !r.card_id && r.session_id == id);
}

function markUnseenChats() {
  $$("#sessionList .sess").forEach(a => a.classList.toggle("unseen", unseenChat(a.dataset.sid)));
}


function newChatMenu(anchor, pid) {
  const old = $("#agentMenu");
  if (old) { old.close(); return; }
  const m = document.createElement("div");
  m.id = "agentMenu";
  m.className = "menu agent-menu";
  m.setAttribute("role", "menu");
  m.innerHTML = `<div class="menu-label">New chat with</div>${state.meta.personas.map(x => `<button type="button" role="menuitem" class="${esc(pc(x.key))}" data-agent="${esc(x.key)}">${initials(x.key)}<span>${esc(x.name)}</span></button>`).join("")}`;
  document.body.append(m);
  const r = anchor.getBoundingClientRect();
  m.style.position = "fixed";
  m.style.top = `${Math.min(r.bottom + 6, innerHeight - m.offsetHeight - 8)}px`;
  m.style.left = `${Math.max(8, r.left)}px`;
  m.style.right = "auto";
  const out = e => { if (!m.contains(e.target) && e.target !== anchor) close(); };
  const close = () => { m.remove(); document.removeEventListener("pointerdown", out, true); removeEventListener("hashchange", close); };
  m.close = close;
  document.addEventListener("pointerdown", out, true);
  addEventListener("hashchange", close);
  m.addEventListener("focusout", e => { const t = e.relatedTarget; if (t && !m.contains(t) && t !== anchor) close(); });
  m.addEventListener("keydown", e => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); anchor.focus(); } });
  $$("[data-agent]", m).forEach(b => b.onclick = () => { close(); newChat(pid, b.dataset.agent); });
  $("button", m).focus();
}

async function loadRecent() {
  const lists = await Promise.all(state.projects.map(p => api("GET", `/api/projects/${p.id}/sessions`).then(l => l.map(s => ({ ...s, pname: p.name }))).catch(() => [])));
  const all = lists.flat().sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  state.chats = all;
  drawRecent();
}

function drawRecent() {
  const live = new Set(state.floor.flatMap(r => r.agents.filter(a => a.state === "working").map(a => a.session_id)));
  const open = location.hash.match(/^#\/p\/\d+\/chat\/(\d+)/)?.[1];
  const cur = mainChatOf(state.chats || [], +open) || open;
  (state.chats || []).forEach(s => { if (s.parent_id && live.has(s.id)) live.add(s.parent_id); });
  const here = location.hash.match(/^#\/p\/(\d+)\/chat/)?.[1];
  const chats = state.chats || [];
  state.pinned = chats.filter(s => s.pinned);
  state.recent = chats.filter(s => !s.pinned && (!here || s.project_id != here) && !s.card_id).slice(0, 8);
  const draw = (box, head, list) => {
    $(head).hidden = box.hidden = !list.length;
    setHTML(box, list.map(s => recentRow(s, live, cur)).join(""));
  };
  draw($("#pinnedList"), "#pinnedHead", state.pinned);
  draw($("#recentList"), "#recentHead", state.recent);
  state.recentCtx = { live, cur };
  const shown = [...(state.pinned || []), ...(state.recent || [])];
  const dock = $("#chatsDock");
  dock.classList.toggle("on", !!cur);
  dock.classList.toggle("live", shown.some(s => live.has(s.id)));
  dock.classList.toggle("unseen", shown.some(s => unseenChat(s.id)));
  if (fly.el) fillChatFly();
}

const fly = { el: null, t: 0, byClick: false };

function fillChatFly() {
  if (!$(".fly-search", fly.el)) {
    const here = location.hash.match(/^#\/p\/(\d+)/)?.[1];
    fly.el.innerHTML = `<div class="fly-head"><b>Chats</b>${here ? `<button type="button" class="fly-new" id="flyNew">${svg(ICON.plus, 14)}New chat</button>` : ""}</div>
      <label class="fly-search">${svg(ICON.search, 14)}<input type="search" placeholder="Search all chats" aria-label="Search all chats" autocomplete="off" spellcheck="false"></label>
      <div class="fly-list"></div>`;
    const nb = $("#flyNew", fly.el);
    if (nb) nb.onclick = e => newChatMenu(e.currentTarget, +here);
    const q = $(".fly-search input", fly.el);
    q.value = fly.q || "";
    q.oninput = () => { fly.q = q.value; fillFlyList(); };
    q.onkeydown = e => {
      if (e.key === "Escape" && q.value) { e.preventDefault(); e.stopPropagation(); q.value = fly.q = ""; fillFlyList(); }
      if (e.key === "ArrowDown" || e.key === "Enter") { const a = $(".fly-list a.rc", fly.el); if (a) { e.preventDefault(); e.key === "Enter" ? a.click() : a.focus(); } }
    };
  }
  fillFlyList();
  placeChatFly();
}

function fillFlyList() {
  const { live, cur } = state.recentCtx || { live: new Set() };
  const row = s => recentRow(s, live, cur, false, true);
  const sec = (label, list) => list.length ? `<div class="fly-label">${label}</div>${list.map(row).join("")}` : "";
  const q = (fly.q || "").trim().toLowerCase();
  let body;
  if (q) {
    const hits = (state.chats || []).filter(s => `${s.title} ${s.pname} ${persona(s.agent).name}`.toLowerCase().includes(q)).slice(0, 30);
    body = sec("Chats", hits.filter(s => !s.card_id)) + sec("Tasks", hits.filter(s => s.card_id)) || `<p class="fly-empty">No chats match “${esc(fly.q.trim())}”.</p>`;
  } else {
    body = sec("Pinned", state.pinned || []) + sec("Recent", state.recent || []) || `<p class="fly-empty">No chats yet. Open a project to start one.</p>`;
  }
  $(".fly-list", fly.el).innerHTML = body;
}

function placeChatFly() {
  const d = $("#chatsDock").getBoundingClientRect(), side = $("#side").getBoundingClientRect(), el = fly.el;
  el.style.left = `${side.right + 10}px`;
  const h = el.offsetHeight;
  el.style.top = `${Math.max(12, Math.min(d.top + d.height / 2 - h / 2, innerHeight - h - 12))}px`;
}

const flyOut = e => { if (fly.el && !fly.el.contains(e.target) && !e.target.closest("#chatsDock, .ctx-menu, #agentMenu")) closeChatFly(); };

function openChatFly(byClick) {
  clearTimeout(fly.t);
  if (byClick) fly.byClick = true;
  if (fly.el) return;
  const el = document.createElement("div");
  el.id = "chatFly";
  el.className = "chat-fly";
  el.setAttribute("role", "dialog");
  el.setAttribute("aria-label", "Chats");
  document.body.append(el);
  fly.el = el;
  fillChatFly();
  const dock = $("#chatsDock");
  dock.setAttribute("aria-expanded", "true");
  dock.classList.add("open");
  el.addEventListener("mouseenter", () => clearTimeout(fly.t));
  el.addEventListener("mouseleave", closeChatFlySoon);
  el.addEventListener("click", e => { if (e.target.closest("a.rc")) closeChatFly(); });
  el.addEventListener("keydown", e => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeChatFly(); dock.focus(); } });
  document.addEventListener("pointerdown", flyOut, true);
}

function closeChatFly() {
  clearTimeout(fly.t);
  fly.el?.remove();
  fly.el = null;
  fly.byClick = false;
  document.removeEventListener("pointerdown", flyOut, true);
  const dock = $("#chatsDock");
  dock?.setAttribute("aria-expanded", "false");
  dock?.classList.remove("open");
}

function closeChatFlySoon() {
  clearTimeout(fly.t);
  if (fly.byClick || $("#agentMenu") || fly.q || document.activeElement?.closest?.(".fly-search")) return;
  fly.t = setTimeout(closeChatFly, 280);
}

function recentRow(s, live, cur, local = false, when = false) {
  return `<a href="#/p/${s.project_id}/chat/${s.id}" class="rc ${s.id == cur ? "on" : ""} ${unseenChat(s.id) ? "unseen" : ""} ${pc(s.agent)}" data-agent="${esc(s.agent)}" ${chatData(s)} title="${esc(s.title)} · ${esc(s.pname)}">${chatIcon(s.id, s.agent, "xs", s.icon)}<span class="rc-txt"><span class="rc-t">${esc(s.title)}</span><span class="rc-p">${live.has(s.id) ? `<i class="live-dot"></i>working · ` : ""}${esc(local ? persona(s.agent).name : s.pname)}</span></span>${when && !live.has(s.id) ? `<time class="rc-when" datetime="${esc(s.updated_at)}" title="${esc(new Date(s.updated_at).toLocaleString())}">${ago(s.updated_at)}</time>` : ""}</a>`;
}

async function loadProjects() {
  const [projects, floor] = await Promise.all([api("GET", "/api/projects"), api("GET", "/api/floor").catch(() => state.floor)]);
  state.projects = projects;
  state.floor = floor;
  drawProjectList();
}

function setNav() {
  const h = location.hash || "#/floor";
  const navKey = /^#\/(skills|agents|templates)/.test(h) ? "#/settings" : h;
  $$("[data-nav]").forEach(a => a.classList.toggle("on", navKey.startsWith("#/" + a.dataset.nav)));
  const cur = h.match(/^#\/p\/(\d+)/)?.[1];
  $$("#projectList a").forEach(a => a.classList.toggle("on", a.getAttribute("href").startsWith(`#/p/${cur}/`)));
}

async function route() {
  const token = state.routeToken = {};
  stopFloor();
  window.snow?.stop();
  document.body.classList.remove("focus");
  closeModal();
  setSide(false);
  setNav();
  if (state.projects) loadRecent();
  const h = location.hash || "#/floor";
  let m;
  try {
    if ((m = h.match(/^#\/p\/(\d+)\/?$/))) return await projectView(+m[1], "overview", null);
    if ((m = h.match(/^#\/p\/(\d+)\/(\w+)(?:\/([^/]+))?/))) return await projectView(+m[1], m[2], m[2] === "skills" ? decodeURIComponent(m[3] || "") : m[3] ? +m[3] : null);
    if (h.startsWith("#/summary")) return await summaryView(h.split("/")[2] || "");
    if (h.startsWith("#/metrics")) return await metricsView();
    if (h.startsWith("#/settings")) return generalView(h.split("/")[2]);
    if (h.startsWith("#/templates")) return await templatesView(+(h.split("/")[2] || 0));
    if (h.startsWith("#/agents")) return await agentsView(h.split("/")[2] || "", +(h.split("/")[3] || 0));
    if (h.startsWith("#/skills")) return await skillsView(decodeURIComponent(h.split("/")[2] || ""));
    return await floorView(h.split("/")[2] || "");
  } catch (err) {
    if (state.routeToken !== token) return;
    errorState($("#pane") || $("#main"), err, route);
  }
}

function setSide(open) {
  document.body.classList.toggle("side-open", open);
  const b = $("#menuBtn");
  if (!b) return;
  b.setAttribute("aria-expanded", open);
  b.setAttribute("aria-label", open ? "Close menu" : "Open menu");
}

const chatData = s => `data-sid="${s.id}" data-pid="${s.project_id}" data-pinned="${s.pinned ? 1 : ""}" data-icon="${esc(s.icon || "")}"`;

async function deleteChat(sid, title) {
  if (!(await askConfirm({ title: "Delete this chat?", body: `“${title}” and its messages will be removed.`, ok: "Delete", danger: true }))) return false;
  if (!(await attempt(() => api("DELETE", `/api/sessions/${sid}`)))) return false;
  try { localStorage.removeItem(`draft:${sid}`); localStorage.removeItem(`att:${sid}`); localStorage.removeItem(`focus:${sid}`); } catch {}
  toast("Chat deleted", "ok");
  return true;
}

function closeCtx() {
  $(".ctx-menu")?.remove();
}

function chatMenu(row, x, y) {
  closeCtx();
  const sid = +row.dataset.sid, pid = +row.dataset.pid, pinned = !!row.dataset.pinned, cur = row.dataset.icon || "";
  const title = row.querySelector(".t, .rc-t, .title")?.textContent || "this chat";
  const m = document.createElement("div");
  m.className = "menu ctx-menu";
  m.setAttribute("role", "menu");
  m.setAttribute("aria-label", `Options for ${title}`);
  m.innerHTML = `<div class="menu-label">Icon</div>
    <div class="icon-grid">${iconChoices().map(i => `<button type="button" role="menuitemradio" aria-checked="${noFlower(cur) === i}" data-icon="${i}" aria-label="Use ${i}">${i}</button>`).join("")}</div>
    ${cur ? `<button type="button" role="menuitem" data-do="reset">${svg(ICON.bubble, 15)}Use the default icon</button>` : ""}
    <div class="menu-sep"></div>
    <button type="button" role="menuitem" data-do="rename">${svg(ICON.edit, 15)}Rename…</button>
    <button type="button" role="menuitem" data-do="pin">${svg(ICON.pin, 15)}${pinned ? "Unpin" : "Pin to top"}</button>
    <button type="button" role="menuitem" class="danger-item" data-do="delete">${svg(ICON.x, 15)}Delete chat</button>`;
  placeMenu(m, x, y);
  const refresh = () => { loadRecent(); route(); };
  const setIcon = async icon => {
    closeCtx();
    if (await attempt(() => api("PATCH", `/api/sessions/${sid}`, { icon }))) refresh();
  };
  m.addEventListener("click", async e => {
    const b = e.target.closest("button");
    if (!b) return;
    if (b.dataset.icon) return setIcon(b.dataset.icon);
    const what = b.dataset.do;
    closeCtx();
    if (what === "reset") setIcon("");
    else if (what === "rename") {
      const t = await askText({ title: "Rename chat", label: "Title", value: title });
      if (t && (await attempt(() => api("PATCH", `/api/sessions/${sid}`, { title: t })))) refresh();
    } else if (what === "pin") {
      if (await setPinned(sid, !pinned)) refresh();
    } else if (what === "delete") {
      if (!(await deleteChat(sid, title))) return;
      const here = location.hash.endsWith(`/chat/${sid}`);
      loadRecent();
      if (here) location.hash = `#/p/${pid}/chat`; else route();
    }
  });
  m.addEventListener("keydown", e => {
    const items = $$("button", m), i = items.indexOf(document.activeElement);
    if (e.key === "Escape") { e.preventDefault(); closeCtx(); row.focus?.(); }
    else if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); items[(i + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length].focus(); }
  });
  m.querySelector('[aria-checked="true"]')?.focus() || m.querySelector("button").focus();
}

function placeMenu(m, x, y) {
  document.body.append(m);
  m.style.left = Math.max(8, Math.min(x, innerWidth - m.offsetWidth - 8)) + "px";
  m.style.top = Math.max(8, Math.min(y, innerHeight - m.offsetHeight - 8)) + "px";
}

const LIST_LINE = /^\s*(?:[-*•+]|\d+[.)])\s+/;

function noteLines(text, wholeIfNoList = false) {
  const raw = text.split(/\r?\n/).filter(l => l.trim() && !/^\s*(```|#{1,6}\s*$|[-*_]{3,}\s*$)/.test(l));
  const listed = raw.filter(l => LIST_LINE.test(l));
  const clean = l => stripMd(l.replace(/^\s*(?:[-*•+]|\d+[.)])?\s*(?:\[[ xX]\])?\s*/, "").replace(/^#{1,6}\s+/, ""));
  if (wholeIfNoList && !listed.length) {
    const one = stripMd(raw.map(clean).join(" "));
    return one ? [one.length > 500 ? one.slice(0, 499) + "…" : one] : [];
  }
  return (wholeIfNoList ? listed : raw).map(clean).filter(Boolean).slice(0, 20).map(l => l.slice(0, 500));
}

async function addNotes(lines, remindAt = "") {
  let n = 0;
  for (const text of lines) {
    try { await api("POST", "/api/sticky", { text, remind_at: remindAt }); n++; } catch (err) { toast(err.message || "Couldn't add to notes"); break; }
  }
  if (!n) return;
  const what = n === 1 ? "1 note" : `${n} notes`;
  toast(remindAt ? `Added ${what}, reminder ${stamp(remindAt)}` : `Added ${what} to your notepad`, "ok", "#/");
}

function noteFromMessage(btn, remind) {
  const msg = btn.closest(".msg");
  const sel = getSelection();
  const picked = sel && !sel.isCollapsed && msg.contains(sel.anchorNode) ? String(sel).trim() : "";
  const lines = picked ? noteLines(picked) : noteLines(btn.dataset.src || "", true);
  if (!lines.length) return;
  if (!remind) return addNotes(lines);
  const r = btn.getBoundingClientRect();
  remindMenu("", r.left, r.bottom + 6, at => at && addNotes(lines, at));
}

function textMenu(text, x, y) {
  closeCtx();
  const lines = noteLines(text);
  const m = document.createElement("div");
  m.className = "menu ctx-menu";
  m.setAttribute("role", "menu");
  m.innerHTML = `<button type="button" role="menuitem" data-do="copy">${svg(ICON.copy, 15)}Copy</button>
    ${lines.length ? `<button type="button" role="menuitem" data-do="note">${svg(ICON.edit, 15)}${lines.length > 1 ? `Add ${lines.length} items to notes` : "Add to notes"}</button>
    <button type="button" role="menuitem" data-do="remind">${svg(ICON.bell, 15)}Remind me…</button>` : ""}`;
  placeMenu(m, x, y);
  m.addEventListener("click", e => {
    const what = e.target.closest("button")?.dataset.do;
    if (!what) return;
    closeCtx();
    if (what === "copy") navigator.clipboard.writeText(text).then(() => toast("Copied", "ok"), () => toast("Copy failed"));
    else if (what === "remind") remindMenu("", x, y, at => at && addNotes(lines, at));
    else addNotes(lines);
  });
  m.addEventListener("keydown", e => { if (e.key === "Escape") { e.preventDefault(); closeCtx(); } });
  m.querySelector("button").focus();
}

const isEditable = t => !!t.closest("input, textarea, [contenteditable]:not([contenteditable=false])");

function readingSelection(target) {
  const sel = getSelection();
  const text = sel && !sel.isCollapsed ? String(sel).trim() : "";
  if (!text || !target.closest(".msgs, .art-doc") || !sel.containsNode(target, true)) return "";
  return text;
}

const PROJECT_EMOJI = ["🌷", "🌱", "🌻", "🚀", "🛒", "🧪", "📊", "🎯", "💼", "🏠", "🎨", "🛠️", "📱", "🐞", "🌍", "📚", "🍀", "⭐", "🔥", "💡", "🧩"];

const MORE_EMOJI = ["💻", "🖥️", "🧠", "🗂️", "📦", "🧰", "⚙️", "🔒", "🔑", "📈", "🧾", "💬", "📣", "🎵", "🎮", "📷", "🎬", "✈️", "🚗", "🏦", "💳", "🛍️", "☕", "🏥", "🎓", "🧭", "🗺️", "⏰", "📅", "✅", "🔍", "🧬", "🌐", "🏗️", "🌈", "⚡", "🏆", "📝", "🎁", "🧲"];

function projectEmojis() {
  const base = themeIcons() === FLOWERS ? PROJECT_EMOJI : [...themeIcons(), ...PROJECT_EMOJI.filter(i => !iconSkip(i))];
  return [...new Set([...base, ...MORE_EMOJI])];
}

function emojiPicker(btn) {
  closeCtx();
  const field = btn.closest(".emoji-field"), input = $("input[name=emoji]", field), cur = input.value;
  const m = document.createElement("div");
  m.className = "menu ctx-menu emoji-menu";
  m.setAttribute("role", "dialog");
  m.setAttribute("aria-label", "Choose an emoji");
  m.innerHTML = `<div class="menu-label">Choose an emoji</div>
    <div class="icon-grid" role="listbox" aria-label="Emoji">${projectEmojis().map(i => `<button type="button" role="option" aria-selected="${i === cur}" data-emoji="${i}" aria-label="${i}">${i}</button>`).join("")}</div>
    ${cur ? `<button type="button" class="emoji-def" data-default="1">${svg(ICON.folder, 15)}Use the default icon</button>` : ""}
    <form class="emoji-own"><input maxlength="4" aria-label="Or type your own emoji" placeholder="Or type your own"><button type="submit">Use</button></form>`;
  const r = btn.getBoundingClientRect();
  placeMenu(m, r.left, r.bottom + 6);
  const pick = (v, def = false) => {
    v = v.trim();
    if (!v && !def) return;
    input.value = v;
    btn.classList.toggle("def-ic", !v);
    if (v) btn.textContent = v; else btn.innerHTML = svg(ICON.folder, 16);
    input.dispatchEvent(new Event("input", { bubbles: true }));
    closeCtx();
    btn.focus();
  };
  m.addEventListener("click", e => {
    const b = e.target.closest("[data-emoji], [data-default]");
    if (b) pick(b.dataset.emoji || "", !!b.dataset.default);
  });
  $(".emoji-own", m).onsubmit = e => { e.preventDefault(); pick($("input", m).value); };
  m.addEventListener("keydown", e => {
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeCtx(); btn.focus(); return; }
    const opts = [...m.querySelectorAll("[data-emoji]")], i = opts.indexOf(document.activeElement);
    if (i < 0) return;
    const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 8, ArrowUp: -8 }[e.key];
    if (step) { e.preventDefault(); opts[Math.max(0, Math.min(opts.length - 1, i + step))].focus(); }
  });
  ([...m.querySelectorAll("[data-emoji]")].find(b => b.dataset.emoji === cur) || $("[data-emoji]", m)).focus();
}

document.addEventListener("click", e => { const b = e.target.closest(".emoji-field .emoji-btn"); if (b) emojiPicker(b); });

function projectMenu(link, x, y) {
  closeCtx();
  const p = state.projects.find(q => q.id === +link.dataset.pid);
  if (!p) return;
  const m = document.createElement("div");
  m.className = "menu ctx-menu";
  m.setAttribute("role", "menu");
  m.setAttribute("aria-label", `Options for ${p.name}`);
  m.innerHTML = `<div class="menu-label">Emoji</div>
    <div class="icon-grid">${(themeIcons() === FLOWERS ? PROJECT_EMOJI : [...themeIcons(), ...PROJECT_EMOJI.filter(i => !iconSkip(i))]).map(i => `<button type="button" role="menuitemradio" aria-checked="${noFlower(p.emoji) === i}" data-emoji="${i}" aria-label="Use ${i}">${i}</button>`).join("")}</div>
    ${p.emoji ? `<button type="button" role="menuitem" data-do="default">${svg(ICON.folder, 15)}Use the default icon</button>` : ""}
    <div class="menu-sep"></div>
    <button type="button" role="menuitem" data-do="open">${svg(ICON.chat, 15)}Open</button>
    <button type="button" role="menuitem" data-do="edit">${svg(ICON.edit, 15)}Edit project…</button>
    <button type="button" role="menuitem" class="danger-item" data-do="delete">${svg(ICON.x, 15)}Delete project…</button>`;
  placeMenu(m, x, y);
  m.addEventListener("click", async e => {
    const b = e.target.closest("button");
    if (!b) return;
    closeCtx();
    if (b.dataset.emoji || b.dataset.do === "default") {
      if (await attempt(() => api("PUT", `/api/projects/${p.id}`, { ...p, emoji: b.dataset.emoji || "" }))) { await loadProjects(); route(); }
    } else if (b.dataset.do === "open") location.hash = `#/p/${p.id}/overview`;
    else if (b.dataset.do === "edit") location.hash = `#/p/${p.id}/settings`;
    else if (b.dataset.do === "delete") {
      if (!(await askConfirm({ title: `Delete “${p.name}”?`, body: "Every chat, card and memory in this project is removed. This cannot be undone.", ok: "Delete project", danger: true }))) return;
      if (!(await attempt(() => api("DELETE", `/api/projects/${p.id}`)))) return;
      toast(`Deleted ${p.name}`, "ok");
      await loadProjects();
      if (location.hash.startsWith(`#/p/${p.id}/`) || location.hash === `#/p/${p.id}`) location.hash = "#/"; else route();
    }
  });
  m.addEventListener("keydown", e => {
    const items = $$("button", m), i = items.indexOf(document.activeElement);
    if (e.key === "Escape") { e.preventDefault(); closeCtx(); }
    else if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); items[(i + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length].focus(); }
  });
  (m.querySelector('[aria-checked="true"]') || m.querySelector("button")).focus();
}

document.addEventListener("contextmenu", e => {
  if (isEditable(e.target)) return;
  e.preventDefault();
  const proj = e.target.closest("#projectList a[data-pid]");
  if (proj) return projectMenu(proj, e.clientX, e.clientY);
  const row = e.target.closest(".sess[data-sid], .rc[data-sid], .chat-head[data-sid]");
  const text = row ? "" : readingSelection(e.target);
  if (row) {
    getSelection()?.removeAllRanges();
    chatMenu(row, e.clientX, e.clientY);
  } else if (text) textMenu(text, e.clientX, e.clientY);
  else closeCtx();
});
document.addEventListener("pointerdown", e => { if (!e.target.closest(".ctx-menu")) closeCtx(); }, true);
addEventListener("hashchange", closeCtx);
addEventListener("hashchange", () => document.body.classList.remove("art-full-on"));
setInterval(() => { if (!document.hidden) $$("time.rc-when[datetime], .home-txt time[datetime]").forEach(t => { t.textContent = ago(t.getAttribute("datetime")); }); }, 60e3);
addEventListener("blur", closeCtx);
addEventListener("resize", closeCtx);

async function setPinned(id, on) {
  const ok = await attempt(() => api("PATCH", `/api/sessions/${id}`, { pinned: on }));
  if (ok) toast(on ? "Chat pinned" : "Chat unpinned", "ok");
  return ok;
}

const PROJECT_TABS = ["overview", "chat", "board", "artifacts", "schedules", "skills", "memory", "settings"];
const TAB_INFO = { overview: ["Overview", ICON.floor], chat: ["Chat", ICON.chat], board: ["Board", ICON.board], artifacts: ["Artifacts", ICON.doc], schedules: ["Schedules", ICON.clock], skills: ["Skills", ICON.helper], memory: ["Memory", ICON.brain], settings: ["Settings", ICON.gear] };
const NATIVE = document.documentElement.classList.contains("native-mac");
const MAC = NATIVE || /Mac|iPhone|iPad/.test(navigator.platform);
const KEY = NATIVE ? { mod: "⌘", shift: "⇧", aria: "Meta" } : MAC ? { mod: "⌥", shift: "⇧", aria: "Alt" } : { mod: "Alt+", shift: "Shift+", aria: "Alt" };

function shortcutProject() {
  const here = +(location.hash.match(/^#\/p\/(\d+)/)?.[1] || 0);
  const pid = here || +(sessionStorage.getItem("lastProject") || 0) || state.projects[0]?.id;
  return state.projects.find(p => p.id === pid);
}

const SHORTCUTS = {
  "new-chat": () => {
    const p = shortcutProject();
    if (!p) return toast("Create a project first", "err");
    if (p.default_agent) return newChat(p.id, p.default_agent);
    newChatMenu($("#main h1") || $("#main"), p.id);
  },
  "new-card": () => {
    const p = shortcutProject();
    if (!p) return toast("Create a project first", "err");
    cardModal(p, { column: "todo", kind: "task", priority: "normal" });
  },
  "shortcuts": () => shortcutSheet(),
};
window.khShortcut = name => { if (SHORTCUTS[name]) SHORTCUTS[name](); };

function shortcutSheet() {
  const m = KEY.mod, s = KEY.shift, cmd = MAC ? "⌘" : "Ctrl+";
  const k = keys => keys.map(x => `<kbd>${esc(x)}</kbd>`).join("");
  const rows = [
    ["Search everything", k([`${cmd}K`]) + " or " + k(["/"])],
    ["New chat", k([`${m}N`])],
    ["New card", k([`${s}${m}N`])],
    ["Project views, Overview to Settings", k([`${m}1`]) + " … " + k([`${m}8`])],
    ["Show or hide the sidebar", k([`${m}B`])],
    ["Focus mode in a chat", k([`${cmd}.`])],
    ["Send a message", k(["Enter"]) + " · new line " + k([`${s}Enter`])],
    ["Close a dialog or menu", k(["Esc"])],
    ...(NATIVE ? [["Settings", k(["⌘,"])], ["Home · Garden · Summary · Metrics", k(["⇧⌘H"]) + k(["⇧⌘G"]) + k(["⇧⌘S"]) + k(["⇧⌘M"])]] : []),
    ["This list", k(["?"])],
  ];
  modal(`<div class="keys-sheet"><h3>Keyboard shortcuts</h3>
    <dl>${rows.map(([what, how]) => `<div><dt>${what}</dt><dd>${how}</dd></div>`).join("")}</dl>
    <div class="actions"><span class="grow"></span><button type="button" class="primary" data-close>Done</button></div></div>`, el => $("[data-close]", el).focus(), { cls: "dialog keys-card" });
}

function handleShortcut(e, typing) {
  const mod = NATIVE ? e.metaKey && !e.ctrlKey && !e.altKey : e.altKey && !e.metaKey && !e.ctrlKey;
  if (e.key === "?" && !typing && !mod && $("#modal").hidden) return SHORTCUTS.shortcuts(), true;
  if (!mod || (typing && !NATIVE)) return false;
  const code = e.code;
  if (code === "Slash") return SHORTCUTS.shortcuts(), true;
  if (code === "KeyN") return SHORTCUTS[e.shiftKey ? "new-card" : "new-chat"](), true;
  if (code === "KeyB" && !e.shiftKey) return $("#collapseBtn").click(), true;
  const n = /^Digit([1-8])$/.exec(code);
  if (n && !e.shiftKey) {
    const here = location.hash.match(/^#\/p\/(\d+)/)?.[1];
    const p = here ? { id: +here } : shortcutProject();
    if (p) location.hash = `#/p/${p.id}/${PROJECT_TABS[+n[1] - 1]}`;
    return true;
  }
  return false;
}

async function newChat(pid, agent) {
  const s = await attempt(() => api("POST", `/api/projects/${pid}/sessions`, { agent }));
  if (s) location.hash = `#/p/${pid}/chat/${s.id}`;
}

function deskHTML(r, a) {
  const p = persona(a.agent);
  const working = a.state === "working";
  return `<a class="desk ${a.state} ${pc(a.agent)}" data-sid="${a.session_id}" href="#/p/${r.id}/chat/${a.session_id}" title="${esc(a.title)}">
    ${working ? `<span class="bubble"><span>${esc(a.activity || "thinking")}</span><span class="dots"><i></i><i></i><i></i></span></span>` : ""}
    <span class="av-ring">${FACE}</span>
    <b>${esc(p.name)}</b>
    <span class="what">${esc(a.title)}</span>
    <span class="when">${working ? dur(a.seconds) : "idle · " + ago(a.updated_at)}</span>
  </a>`;
}

const FLOOR_FILTERS = {
  working: { label: "Agents working", empty: "No agents are working right now." },
  qa: { label: "Waiting for your review", empty: "Nothing is waiting for your review.", match: c => c.column === "qa" },
  bugs: { label: "Open bugs", empty: "No open bugs. Nice.", match: c => c.kind === "bug" && c.column !== "done" },
  done: { label: "Done", empty: "Nothing is done yet.", match: c => c.column === "done" },
};

function roomHTML(r, onlyWorking) {
  const n = r.agents.filter(a => a.state === "working").length;
  const c = r.counts;
  const agents = onlyWorking ? r.agents.filter(a => a.state === "working") : r.agents;
  return `<article class="room">
    <div class="room-head"><a href="#/p/${r.id}/overview">${esc(r.name)}</a>
      <span class="room-pills">${n ? `<span class="pill live"><span class="live-dot"></span>${n} working</span>` : `<span class="pill">quiet</span>`}</span></div>
    <div class="room-floor">${agents.map(a => deskHTML(r, a)).join("") || `<div class="room-empty">${svg(ICON.sprout, 36, 1.6)}<p>No one at their desk yet.</p><a href="#/p/${r.id}/chat">Start a chat</a></div>`}</div>
    <a class="room-stats" href="#/p/${r.id}/board" aria-label="Open the ${esc(r.name)} board">
      <div class="mini-bar">${["todo", "doing", "qa", "done"].map(k => `<i data-col="${k}" style="--n:${c[k] || 0}"></i>`).join("")}</div>
      <div class="counts"><span>${c.todo || 0} to do</span><span>${c.doing || 0} doing</span><span>${c.qa || 0} in QA</span><span>${c.done || 0} done</span>${c.bugs ? `<span class="bug">${c.bugs} open bug${c.bugs > 1 ? "s" : ""}</span>` : ""}</div>
    </a>
  </article>`;
}

async function drawCardList(el, rooms, f) {
  const sets = await Promise.all(rooms.map(r => api("GET", `/api/projects/${r.id}/cards`).then(cs => [r, cs.filter(f.match)], () => [r, []])));
  const groups = sets.filter(([, cs]) => cs.length);
  if (!groups.length) { el.innerHTML = `<div class="empty small floor-empty"><p>${f.empty}</p></div>`; return; }
  el.innerHTML = groups.map(([r, cs]) => `<section class="flist">
    <div class="flist-head"><a href="#/p/${r.id}/board">${esc(r.name)}</a><span class="count">${cs.length}</span></div>
    ${cs.map(c => `<button type="button" class="frow" data-pid="${r.id}" data-cid="${c.id}">
      <span class="tag kind-${c.kind}">${c.kind}</span>
      <span class="ftitle">${esc(c.title)}</span>
      ${c.priority !== "normal" ? `<span class="tag prio-${c.priority}">${c.priority}</span>` : ""}
      ${c.running ? `<span class="running ${pc(c.agent)}"><span class="live-dot"></span>${esc(persona(c.agent).name)} working</span>` : ""}
      <span class="fcol">${COLNAME[c.column] || c.column}</span><span class="fid">#${c.id}</span>
    </button>`).join("")}
  </section>`).join("");
  $$(".frow", el).forEach(b => b.onclick = () => {
    const [, cs] = groups.find(([r]) => r.id === +b.dataset.pid);
    const p = state.projects.find(x => x.id === +b.dataset.pid);
    if (p) cardModal(p, cs.find(c => c.id === +b.dataset.cid));
  });
}

const STATUSNAME = { ok: "Finished", error: "Failed", stopped: "Stopped", running: "Running" };

function localDay(d = new Date()) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function dayLabel(day) {
  const d = new Date(day + "T00:00:00");
  const t = new Date();
  t.setHours(0, 0, 0, 0);
  const diff = Math.round((t - d) / 86400000);
  const long = d.toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
  return diff === 0 ? "Today · " + long : diff === 1 ? "Yesterday · " + long : long;
}

function agentName(key) {
  return key ? persona(key).name : "Agent";
}

function openCardFrom(root) {
  $$("button.frow", root).forEach(b => b.onclick = async () => {
    const p = state.projects.find(x => x.id === +b.dataset.pid);
    if (!p) return;
    const cs = await attempt(() => api("GET", `/api/projects/${p.id}/cards`));
    const c = cs && cs.find(x => x.id === +b.dataset.cid);
    if (c) cardModal(p, c);
    else toast("This card no longer exists.", "err");
  });
}

async function summaryView(day) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) day = localDay();
  const main = $("#main");
  const d = await api("GET", "/api/digest?day=" + day);
  const pname = id => d.projects.find(p => p.id === id)?.name || "";
  const multi = d.projects.length > 1;
  const chatRow = c => `<a class="frow" href="#/p/${c.project_id}/chat/${c.session_id}">
      <span class="ftitle">${esc(c.title)}${c.error ? `<small class="ferr">${esc(c.error)}</small>` : ""}</span>
      <span class="fcol">${esc(agentName(c.agent))}${multi ? " · " + esc(pname(c.project_id)) : ""}</span>
      <span class="fcol">${c.runs > 1 ? c.runs + " runs · " : ""}<span title="About ${usd(c.cost_usd)}">${tokText(c.tokens)}</span></span>
      <span class="tag st-${c.status}">${STATUSNAME[c.status] || esc(c.status)}</span>
    </a>`;
  const cardRow = c => `<button type="button" class="frow" data-pid="${c.project_id}" data-cid="${c.id}">
      <span class="tag kind-${c.kind}">${c.kind}</span><span class="ftitle">${esc(c.title)}</span>
      ${multi ? `<span class="fcol">${esc(pname(c.project_id))}</span>` : ""}
      <span class="fcol">${COLNAME[c.column] || c.column}</span><span class="fid">#${c.id}</span>
    </button>`;
  const list = (title, rows, row, empty, total) => `<section class="flist">
      <div class="flist-head"><h2>${title}</h2><span class="count">${total ?? rows.length}</span></div>
      ${rows.length ? rows.map(row).join("") : `<p class="flist-empty">${empty}</p>`}
    </section>`;
  const step = (to, label, ch) => to
    ? `<a class="btn icon" href="#/summary/${to}" aria-label="${label}" title="${label}">${ch}</a>`
    : `<span class="btn icon off" aria-hidden="true">${ch}</span>`;
  const today = day === localDay();
  main.innerHTML = `<header class="page-head hero">
      <div><p class="kicker">${esc(dayLabel(d.day))}</p><h1>Summary</h1></div>
      <div class="acts">${step(d.prev, "Previous day", "←")}${today ? "" : `<a class="btn" href="#/summary">Today</a>`}${step(d.next, "Next day", "→")}</div>
    </header>
    <section class="stats" aria-label="This day">
      <div class="stat"><p>Agent runs</p><b>${d.runs}</b></div>
      <div class="stat"><p>Failed</p><b class="${d.failed.length ? "bad" : ""}">${d.failed.length}</b></div>
      <div class="stat"><p>Cards done</p><b>${d.done_count}</b></div>
      <div class="stat"><p>Waiting for your review</p><b>${d.waiting_count}</b></div>
    </section>
    <div class="flists">
      ${d.waiting.length ? list("Waiting for your review", d.waiting, cardRow, "", d.waiting_count) : ""}
      ${d.failed.length ? list("Failed", d.failed, chatRow, "") : ""}
      ${list("What agents worked on", d.chats, chatRow, today ? "No agent has run yet today." : "No agent ran on this day.")}
      ${list("Cards done", d.done, cardRow, "No card was finished on this day.", d.done_count)}
      ${d.created.length ? list("New cards", d.created, cardRow, "", d.created_count) : ""}
    </div>`;
  openCardFrom(main);
}

function hours(h) {
  if (h == null) return "—";
  if (h < 1) return Math.max(1, Math.round(h * 60)) + "m";
  return h < 48 ? h.toFixed(1) + "h" : (h / 24).toFixed(1) + "d";
}

function bars(daily, key, opts = {}) {
  const W = 600, H = 120, P = 2;
  const max = Math.max(...daily.map(d => d[key]), 0);
  if (!max) return `<p class="m-empty">${opts.empty || "Nothing in this window."}</p>`;
  const bw = (W - P * 2) / daily.length;
  const fmt = opts.fmt || (v => String(v));
  const rect = (i, v, cls) => {
    const h = Math.max(v ? 2 : 0, (v / max) * (H - P * 2));
    return `<rect class="${cls}" x="${(P + i * bw + bw * 0.15).toFixed(1)}" y="${(H - P - h).toFixed(1)}" width="${(bw * 0.7).toFixed(1)}" height="${h.toFixed(1)}"/>`;
  };
  const label = d => new Date(d.day + "T00:00:00").toLocaleDateString(undefined, { day: "numeric", month: "short" });
  return `<svg class="m-bars" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(opts.label || key)} per day">
      ${daily.map((d, i) => `<g><title>${esc(label(d))}: ${esc(fmt(d[key]))}${opts.stack && d[opts.stack] ? ` (${d[opts.stack]} failed)` : ""}</title>
        <rect class="m-hit" x="${(P + i * bw).toFixed(1)}" y="0" width="${bw.toFixed(1)}" height="${H}"/>
        ${rect(i, d[key], opts.stack ? "m-bar runs" : "m-bar")}${opts.stack ? rect(i, d[opts.stack], "m-bar bad") : ""}</g>`).join("")}
    </svg>
    <div class="m-axis"><span>${esc(label(daily[0]))}</span><span>${esc(label(daily[daily.length - 1]))}</span></div>`;
}

async function metricsView() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  const days = ["7", "30", "90"].includes(q.get("days")) ? q.get("days") : "30";
  const pid = state.projects.some(p => p.id === +q.get("project")) ? q.get("project") : "";
  const main = $("#main");
  const m = await api("GET", `/api/metrics?days=${days}${pid ? "&project=" + pid : ""}`);
  const pname = pid ? state.projects.find(p => p.id === +pid).name : "All projects";
  const go = (d, p) => { location.hash = `#/metrics?days=${d}${p ? "&project=" + p : ""}`; };
  const tile = (n, label, sub, cls = "") => `<div class="stat"><p>${label}</p><b class="${cls}">${n}</b>${sub ? `<small>${sub}</small>` : ""}</div>`;
  const table = (rows, first) => rows.length ? `<table class="m-table"><thead><tr><th>${first}</th><th class="num">Runs</th><th class="num">Failed</th><th class="num">Tokens</th><th class="num" title="${COST_NOTE}">About</th></tr></thead><tbody>
      ${rows.map(r => `<tr><td>${r.project_id ? `<a href="#/p/${r.project_id}/board">${esc(r.name || "Deleted project")}</a>` : esc(agentName(r.key))}</td>
        <td class="num">${r.runs}</td><td class="num ${r.failed ? "bad" : ""}">${r.failed}</td><td class="num">${tokens(r.tokens)}</td><td class="num">${usd(r.cost_usd)}</td></tr>`).join("")}
    </tbody></table>` : `<p class="m-empty">No runs in this window.</p>`;
  const wip = ["todo", "doing", "qa"].map(k => `<div><p>${COLNAME[k]}</p><b>${m.wip[k] || 0}</b></div>`).join("");
  main.innerHTML = `<header class="page-head hero">
      <div><p class="kicker">Last ${days} days · ${esc(pname)}</p><h1>Metrics</h1></div>
      <div class="acts">
        <select id="mProject" aria-label="Project"><option value="">All projects</option>${state.projects.map(p => `<option value="${p.id}" ${String(p.id) === pid ? "selected" : ""}>${esc(p.name)}</option>`).join("")}</select>
        <select id="mDays" aria-label="Window">${["7", "30", "90"].map(d => `<option value="${d}" ${d === days ? "selected" : ""}>Last ${d} days</option>`).join("")}</select>
      </div>
    </header>
    <section class="stats m-tiles" aria-label="Totals">
      ${tile(m.runs, "Agent runs", m.stopped ? `${m.stopped} stopped` : "")}
      ${tile(m.success_rate == null ? "—" : Math.round(m.success_rate * 100) + "%", "Success rate", m.failed ? `${m.failed} failed` : "")}
      ${tile(m.done, "Cards done", "")}
      ${tile(hours(m.cycle_p50_hours), "Cycle time p50", m.cycle_count ? `created → done, ${m.cycle_count} cards` : "")}
      ${tile(tokens(m.tokens_per_week), "Tokens / week", `${tokens(m.input_tokens + m.output_tokens)} in ${days} days · ${tokens(m.output_tokens)} out`)}
      ${tile(usd(m.cost_per_week), "About / week", `${usd(m.cost_usd)} in ${days} days, API-equivalent`, "quiet")}
    </section>
    <div class="m-grid">
      <section class="m-card"><h2>Tokens per day</h2>${bars(m.daily, "tokens", { fmt: tokens, label: "Tokens", empty: "No Claude usage in this window." })}</section>
      <section class="m-card"><h2>Runs per day <span class="m-key"><i class="runs"></i>all<i class="bad"></i>failed</span></h2>${bars(m.daily, "runs", { stack: "failed", label: "Runs", empty: "No runs in this window." })}</section>
      <section class="m-card"><h2>Cards done per day</h2>${bars(m.daily, "done", { label: "Cards done", empty: "No card was finished in this window." })}</section>
      <section class="m-card"><h2>Work in progress <span class="m-note">now</span></h2><div class="m-wip">${wip}</div></section>
      <section class="m-card wide"><h2>By agent</h2>${table(m.by_agent, "Agent")}</section>
      ${pid ? "" : `<section class="m-card wide"><h2>By project</h2>${table(m.by_project, "Project")}</section>`}
    </div>
    <p class="m-foot">${COST_NOTE}. Side questions count toward cost and tokens, not runs.</p>`;
  $("#mDays").onchange = e => go(e.target.value, pid);
  $("#mProject").onchange = e => go(days, e.target.value);
}

const TPL_KIND = { card: "Card", prompt: "Chat prompt" };

function fillTemplate(text, values) {
  return text.replace(/\{\{\s*([^{}]{1,40}?)\s*\}\}/g, (all, k) => (values[k] ?? "").trim() || all);
}

function tplFieldsHTML(t) {
  return t.fields.map((f, i) => `<label>${esc(f.charAt(0).toUpperCase() + f.slice(1))}<input data-field="${esc(f)}" ${i === 0 ? "autofocus" : ""}></label>`).join("");
}

function tplValues(root) {
  return Object.fromEntries($$("[data-field]", root).map(i => [i.dataset.field, i.value]));
}

function askTemplate(t) {
  if (!t.fields.length) return Promise.resolve({});
  return new Promise(resolve => {
    modal(`<form class="form" id="tplFill"><h3>${esc(t.name)}</h3>
        <p class="muted small">Fill in the blanks. Anything you leave empty stays as {{…}} so you can edit it after.</p>
        ${tplFieldsHTML(t)}
        <div class="actions"><span class="grow"></span><button type="button" data-close>Cancel</button><button class="primary">Use template</button></div></form>`, (el, close) => {
      $("#tplFill", el).onsubmit = e => { e.preventDefault(); close(tplValues(el)); };
      const first = $("[data-field]", el); if (first) first.focus();
    }, { cls: "dialog", done: v => resolve(v && typeof v === "object" ? v : null) });
  });
}

async function agentsView(key, pid) {
  if (!state.projects) await loadProjects().catch(() => {});
  if (pid && !state.projects.some(x => x.id === pid)) { location.replace(`#/agents/${key}`); return; }
  const list = await api("GET", `/api/agents${pid ? `?project=${pid}` : ""}`);
  const a = list.find(x => x.key === key);
  if (!a) {
    if (list.length) location.replace(`#/agents/${list[0].key}${pid ? `/${pid}` : ""}`);
    else $("#main").innerHTML = `<div class="empty"><h3>No agents</h3><p>Khinetic has no agents to show.</p></div>`;
    return;
  }
  const proj = state.projects.find(x => x.id === pid);
  const mine = pid ? a.project : a.global;
  $("#main").innerHTML = `${settingsHead("agents")}<header class="page-head row set-sub"><div><p class="sub">Each agent has a built-in role that improves with Khinetic updates. Add your own standing instructions on top. They are never overwritten, and agents can suggest new ones for you to approve in chat.</p></div></header>
    <div class="skills agents"><div class="skill-list">${list.map(x => `<a href="#/agents/${x.key}${pid ? `/${pid}` : ""}" class="${pc(x.key)} ${x.key === key ? "on" : ""}">${initials(x.key)}<span><b>${esc(x.name)}</b><span>${x.global || x.project ? "Has your instructions" : "Built-in role only"}</span></span></a>`).join("")}</div>
    <div class="skill-edit"><form class="form" id="agentForm">
      <label>Applies to<select id="agentScope"><option value="0">All projects</option>${state.projects.map(x => `<option value="${x.id}" ${x.id === pid ? "selected" : ""}>${esc(x.name)} only</option>`).join("")}</select></label>
      ${pid && a.global ? `<div class="field-note"><b>From all projects</b><pre class="role-pre">${esc(a.global)}</pre></div>` : ""}
      <label>Your instructions for ${esc(a.name)}${proj ? ` in ${esc(proj.name)}` : ""} <span class="muted">One per line. They win over the built-in role when they conflict.</span><textarea name="body" rows="10" placeholder="${esc(pid ? "e.g. Use our story template. Link the Jira epic in every story." : "e.g. Write test cases as a table with ID, Steps, Expected. Keep answers under 200 words.")}">${esc(mine)}</textarea></label>
      <div class="actions">${mine ? `<button type="button" class="danger" id="agentClear">Clear</button>` : ""}<span class="grow"></span><button class="primary">Save</button></div>
      <details class="role-more"><summary>Built-in role</summary><pre class="role-pre">${esc(a.base)}</pre></details>
      <details class="role-more"><summary>Full prompt ${esc(a.name)} gets${proj ? ` in ${esc(proj.name)}` : ""}</summary><pre class="role-pre">${esc(a.prompt)}</pre></details>
    </form></div></div>`;
  $("#agentScope").onchange = e => { location.hash = `#/agents/${key}${+e.target.value ? `/${e.target.value}` : ""}`; };
  const save = async body => {
    if (await attempt(() => api("PUT", `/api/agents/${key}/notes`, { project_id: pid, body }))) { toast(body.trim() ? "Saved" : "Cleared", "ok"); route(); }
  };
  $("#agentForm").onsubmit = e => { e.preventDefault(); save(e.target.body.value); };
  const clear = $("#agentClear");
  if (clear) clear.onclick = async () => {
    if (await askConfirm({ title: `Clear your instructions for ${a.name}?`, body: proj ? `Only the ones for ${proj.name}.` : "Only the ones for all projects.", ok: "Clear", danger: true })) save("");
  };
}

async function templatesView(id) {
  const ts = await api("GET", "/api/templates");
  const scopeName = t => t.project_id ? (state.projects.find(p => p.id === t.project_id)?.name || "Deleted project") : "All projects";
  const group = kind => {
    const xs = ts.filter(t => t.kind === kind);
    return `<div class="list-head">${kind === "card" ? "Cards" : "Chat prompts"}</div>` + (xs.map(t => `<a href="#/templates/${t.id}" class="${t.id === id ? "on" : ""}"><b>${esc(t.name)}</b><span>${esc(scopeName(t))}${t.fields.length ? " · " + t.fields.length + " blank" + (t.fields.length > 1 ? "s" : "") : ""}</span></a>`).join("") || `<p class="muted small list-empty">None yet.</p>`);
  };
  $("#main").innerHTML = `${settingsHead("templates")}<header class="page-head row set-sub"><div><p class="sub">Reusable cards and chat prompts. Write <code>{{field}}</code> where a value goes; you fill it in each time you use the template.</p></div>
      <div class="acts"><button class="primary" id="newTpl">New template</button></div></header>
    <div class="skills"><div class="skill-list tpl-list">${group("card")}${group("prompt")}</div>
      <div class="skill-edit" id="tplEdit"><div class="empty"><div class="empty-icon">${svg(ICON.doc, 26)}</div><h3>Pick a template</h3><p>Use card templates from <b>New card</b> on a board, and chat prompts from the templates button next to the message box.</p></div></div></div>`;
  $("#newTpl").onclick = () => tplEditor({ kind: "card", name: "", title: "", body: "", card_kind: "task", priority: "normal", agent: "", project_id: null, fields: [] }, true);
  if (id) {
    const t = ts.find(x => x.id === id);
    if (t) tplEditor(t, false);
    else { toast("That template no longer exists"); history.replaceState(null, "", "#/templates"); }
  }
}

function tplEditor(t, isNew) {
  const el = $("#tplEdit");
  const agents = state.meta.personas.filter(x => x.key !== "lead");
  el.innerHTML = `<form class="form" id="tplForm">
    ${isNew ? `<div class="seg" role="radiogroup" aria-label="Type">${Object.entries(TPL_KIND).map(([k, v]) => `<label><input type="radio" name="kind" value="${k}" ${t.kind === k ? "checked" : ""}>${v}</label>`).join("")}</div>` : `<p class="scope-note">${svg(ICON.doc, 14)}${TPL_KIND[t.kind]} template</p><input type="hidden" name="kind" value="${t.kind}">`}
    <div class="row2">
      <label>Name<input name="name" required maxlength="80" value="${esc(t.name)}" placeholder="${t.kind === "card" ? "Regression test plan" : "Test this page"}"></label>
      <label>Use in<select name="project_id"><option value="">All projects</option>${state.projects.map(p => `<option value="${p.id}" ${t.project_id === p.id ? "selected" : ""}>${esc(p.name)} only</option>`).join("")}</select></label>
    </div>
    <div class="tpl-card">
      <label>Card title<input name="title" value="${esc(t.title)}" placeholder="Regression test: {{feature}}"></label>
      <div class="row3">
        <label>Kind<select name="card_kind">${state.meta.kinds.map(k => `<option ${t.card_kind === k ? "selected" : ""}>${k}</option>`).join("")}</select></label>
        <label>Priority<select name="priority">${state.meta.priorities.map(k => `<option ${t.priority === k ? "selected" : ""}>${k}</option>`).join("")}</select></label>
        <label>Runs with<select name="agent"><option value="">Pick when run</option>${agents.map(x => `<option value="${x.key}" ${t.agent === x.key ? "selected" : ""}>${esc(x.name)}</option>`).join("")}</select></label>
      </div>
    </div>
    <label><span><span class="tpl-body-label">${t.kind === "card" ? "Card details" : "Message"}</span> <span class="muted">markdown</span></span><textarea name="body" rows="12">${esc(t.body)}</textarea></label>
    <p class="muted small" id="tplFields"></p>
    <div class="actions">${isNew ? "" : `<button type="button" class="danger" id="delTpl">Delete</button>`}<span class="grow"></span>${isNew ? "" : `<button type="button" id="tryTpl">Try it</button>`}<button class="primary">Save template</button></div>
  </form>`;
  const form = $("#tplForm", el);
  const sync = () => {
    const kind = form.kind.value || $("[name=kind]:checked", form)?.value;
    $(".tpl-card", form).hidden = kind !== "card";
    $(".tpl-body-label", form).textContent = kind === "card" ? "Card details" : "Message";
    const text = (kind === "card" ? form.title.value + "\n" : "") + form.body.value;
    const fields = [...new Set([...text.matchAll(/\{\{\s*([^{}]{1,40}?)\s*\}\}/g)].map(m => m[1]))];
    $("#tplFields", form).textContent = fields.length ? "Blanks to fill in: " + fields.join(", ") : "No blanks. Add {{name}} wherever a value changes each time.";
  };
  form.oninput = sync;
  sync();
  $("[name=name]", form).focus();
  form.onsubmit = async e => {
    e.preventDefault();
    const f = Object.fromEntries(new FormData(form));
    f.project_id = f.project_id ? +f.project_id : null;
    const saved = await attempt(() => api(isNew ? "POST" : "PUT", isNew ? "/api/templates" : `/api/templates/${t.id}`, f));
    if (!saved) return;
    toast("Saved", "ok");
    if (location.hash === `#/templates/${saved.id}`) templatesView(saved.id); else location.hash = `#/templates/${saved.id}`;
  };
  const del = $("#delTpl", el);
  if (del) del.onclick = async () => {
    if (!(await askConfirm({ title: `Delete “${t.name}”?`, body: "Cards and chats made from it stay as they are.", ok: "Delete", danger: true }))) { templatesView(t.id); return; }
    if (await attempt(() => api("DELETE", `/api/templates/${t.id}`))) location.hash = "#/templates";
  };
  const tryBtn = $("#tryTpl", el);
  if (tryBtn) tryBtn.onclick = async () => {
    const v = await askTemplate(t);
    if (!v) return;
    const out = t.kind === "card" ? `${fillTemplate(t.title, v)}\n\n${fillTemplate(t.body, v)}` : fillTemplate(t.body, v);
    modal(`<div class="form"><h3>Preview</h3><pre class="tpl-preview">${esc(out)}</pre><div class="actions"><span class="grow"></span><button type="button" data-close>Close</button></div></div>`, null, { cls: "dialog" });
  };
}

async function promptTemplateMenu(projectId, input, anchor) {
  const ts = (await attempt(() => api("GET", `/api/templates?project=${projectId}`)) || []).filter(t => t.kind === "prompt");
  const old = $("#tplMenu");
  if (old) { old.remove(); return; }
  const menu = document.createElement("div");
  menu.id = "tplMenu";
  menu.className = "menu tpl-menu";
  menu.setAttribute("role", "menu");
  menu.innerHTML = `<div class="menu-label">Chat prompts</div>${ts.map(t => `<button type="button" role="menuitem" data-tpl="${t.id}"><b>${esc(t.name)}</b><span>${esc(stripMd(t.body).slice(0, 80))}</span></button>`).join("") || `<p class="muted small">No chat prompts yet.</p>`}
    <a href="#/templates" class="tpl-manage">Manage templates</a>`;
  anchor.parentElement.appendChild(menu);
  const off = e => { if (!menu.contains(e.target) && e.target !== anchor && !anchor.contains(e.target)) { menu.remove(); document.removeEventListener("mousedown", off); } };
  document.addEventListener("mousedown", off);
  menu.onkeydown = e => { if (e.key === "Escape") { e.preventDefault(); menu.remove(); anchor.focus(); } };
  $$("[data-tpl]", menu).forEach(b => b.onclick = async () => {
    menu.remove();
    document.removeEventListener("mousedown", off);
    const t = ts.find(x => x.id === +b.dataset.tpl);
    const v = await askTemplate(t);
    if (!v) { input.focus(); return; }
    const text = fillTemplate(t.body, v);
    input.value = input.value.trim() ? input.value.replace(/\s*$/, "\n\n") + text : text;
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.focus();
    input.setSelectionRange(input.value.length, input.value.length);
  });
  const first = $("button", menu); if (first) first.focus();
}

const THEMES = [
  { key: "calm", name: "Calm", note: "Quiet stone, lake blue", dots: ["#14181A", "#3E6A86", "#F6F7F6"] },
  { key: "rose", name: "Rose", note: "Cream, peach and raspberry", dots: ["#1E1921", "#C23A6E", "#FFF5F1"] },
  { key: "dusk", name: "Dusk", note: "Midnight blue, soft lavender", dots: ["#0F1220", "#8B7CF6", "#F4F3FA"] },
  { key: "sage", name: "Sage", note: "Charcoal, sage green, serif", dots: ["#151714", "#8FB08A", "#F3F2EC"] },
  { key: "mist", name: "Mist", note: "Cool black, soft teal", dots: ["#0D1114", "#4CC9C4", "#F0F5F6"] },
];

const FONTS = [
  { key: "theme", name: "Theme", note: "What the theme picks" },
  { key: "rounded", name: "Rounded", note: "Soft, friendly letters" },
  { key: "inter", name: "Inter", note: "Clean and even" },
  { key: "system", name: "System", note: "San Francisco, like macOS" },
  { key: "serif", name: "Serif", note: "Bookish and calm" },
  { key: "mono", name: "Mono", note: "Every letter the same width" },
];
const TEXT_SIZES = [[0.9, "Small"], [1, "Default"], [1.1, "Large"], [1.2, "Larger"], [1.35, "Largest"]];

const BREAKS = [
  { key: "water", every: 30, icon: "💧", text: "Drink some water", next: "30 minutes" },
  { key: "restroom", every: 120, icon: "🚻", text: "Restroom break", next: "2 hours" },
];

function setupBreaks() {
  const last = k => +localStorage.getItem("break-" + k) || 0;
  const reset = k => localStorage.setItem("break-" + k, Date.now());
  BREAKS.forEach(b => { if (!last(b.key)) reset(b.key); });
  const tick = () => {
    if (localStorage.getItem("breaks") === "off") return;
    BREAKS.forEach(b => {
      const gap = Date.now() - last(b.key), every = b.every * 60000;
      if (gap < every) return;
      reset(b.key);
      if (gap > 2 * every) return;
      if ("Notification" in window && Notification.permission === "granted") new Notification(`${b.icon} ${b.text}`, { tag: "break-" + b.key, body: `Next reminder in ${b.next}.` });
      else toast(`${b.icon} ${b.text}`);
    });
  };
  tick();
  setInterval(tick, 30000);
  window.drawBreaks = () => BREAKS.forEach(b => reset(b.key));
}

function themeGridHTML(cur) {
  return `<div class="theme-grid" role="radiogroup" aria-label="Theme">${THEMES.map(t => `<button type="button" role="radio" aria-checked="${t.key === cur}" data-theme="${t.key}" class="theme-pick ${t.key === cur ? "on" : ""}">
        <span class="theme-prev" style="background:${t.dots[2]}"><i style="background:${t.dots[0]}"></i><i style="background:${t.dots[1]}"></i></span>
        <span class="tname"><b>${t.name}</b><small>${t.note}</small></span></button>`).join("")}</div>`;
}

function fontGridHTML(cur) {
  return `<div class="font-grid" role="radiogroup" aria-label="Font">${FONTS.map(f => `<button type="button" role="radio" aria-checked="${f.key === cur}" data-font="${f.key}" class="font-pick ${f.key === cur ? "on" : ""}">
        <span class="font-prev">Aa</span><span class="tname"><b>${f.name}</b><small>${f.note}</small></span></button>`).join("")}</div>`;
}

function textSizeHTML(size) {
  if (NATIVE && document.documentElement.dataset.zoom === "off") return `<small class="muted">Update the Khinetic app to change the text size.</small>`;
  if (!NATIVE) return `<small class="muted">Use your browser's zoom: <kbd>⌘</kbd> <kbd>+</kbd> and <kbd>⌘</kbd> <kbd>−</kbd></small>`;
  return `<div class="mode-seg size-seg" role="radiogroup" aria-label="Text size">${TEXT_SIZES.map(([k, l]) => `<button type="button" role="radio" aria-checked="${k === size}" data-size="${k}" class="${k === size ? "on" : ""}" title="${l} · ${Math.round(k * 100)}%"><span style="font-size:${Math.round(11 * k)}px">A</span></button>`).join("")}</div>`;
}

function fontPreviewHTML() {
  return `<div class="font-sample" aria-label="Preview"><h4>Plan the week</h4><p>Agents picked up three cards overnight. The <code>release.yml</code> fix is ready for you to review, and two notes are waiting in chat.</p><small class="muted">Tuesday · 9:41 · 1,204 tokens</small></div>`;
}

function modeSegHTML(mode) {
  return `<div class="mode-seg" role="radiogroup" aria-label="Mode">${[["system", "System"], ["light", "Light"], ["dark", "Dark"]].map(([k, l]) => `<button type="button" role="radio" aria-checked="${k === mode}" data-mode="${k}" class="${k === mode ? "on" : ""}">${l}</button>`).join("")}</div>`;
}

function welcomeLook() {
  const store = k => { try { return localStorage.getItem(k); } catch { return "x"; } };
  if (store("looked")) return;
  const mark = () => { try { localStorage.setItem("looked", "1"); } catch {} };
  const had = store("theme");
  if (had === "sage" && store("mode") === "dark") return mark();
  const draw = el => {
    const d = document.documentElement.dataset;
    $(".look-body", el).innerHTML = `${themeGridHTML(d.theme)}<div class="look-mode"><span><b>Mode</b><small>Follow your Mac, or always light or dark.</small></span>${modeSegHTML(d.mode)}</div>`;
    bindAppearance(el, () => draw(el));
  };
  modal(`<div class="look"><h3>${had ? "Try the new look" : "Pick your look"}</h3>
    <p class="muted">${had ? "Khinetic now starts in Sage, dark. Click to try it, or keep what you have." : "Click a theme to see it right away."} You can change this any time in Settings.</p>
    <div class="look-body"></div>
    <div class="actions"><span class="grow"></span><button type="button" class="primary" data-close>Done</button></div></div>`, el => { draw(el); $("[data-close]", el).focus(); }, { cls: "wide look-card", done: mark });
}

const setRow = (title, sub, control = "", cls = "") => `<div class="set-row ${cls}"><span><b>${title}</b>${sub ? `<small>${sub}</small>` : ""}</span>${control}</div>`;

function appearanceHTML() {
  const cur = document.documentElement.dataset.theme, mode = document.documentElement.dataset.mode;
  const row = setRow;
  return `<section class="set-sec"><h3>Appearance</h3>
      ${themeGridHTML(cur)}
      <div class="set-list">${row("Paper texture", "A faint grain behind the page.", `<span class="switch"><input type="checkbox" role="switch" id="textureOn" aria-label="Paper texture" ${document.documentElement.dataset.texture !== "off" ? "checked" : ""}><span class="slider"></span></span>`)}${window.snow?.available() ? row("Snow", "Falls on the home page and settles on the cards and the bottom of the window. Move the pointer through a drift to brush it away, or drag along it to roll a snowball and throw it.", `<span class="switch"><input type="checkbox" role="switch" id="snowOn" aria-label="Snow" ${window.snow.on() ? "checked" : ""}><span class="slider"></span></span>`) : ""}${row("Mode", "Follow your Mac, or always light or dark.", modeSegHTML(mode))}</div>
    </section>
    <section class="set-sec"><h3>Text</h3>
      ${fontGridHTML(document.documentElement.dataset.font)}
      <div class="set-list">${row("Text size", "Makes everything bigger or smaller, like zooming in.", textSizeHTML(Number(document.documentElement.dataset.textSize) || 1))}${row("Preview", "", fontPreviewHTML())}</div>
    </section>`;
}

function remindersHTML() {
  const breaksOn = localStorage.getItem("breaks") !== "off";
  return `<section class="set-sec"><h3>Reminders</h3><div class="set-list">
      ${notifyRowHTML(setRow)}
      ${setRow("Break reminders", "Drink water every 30 minutes, take a break every 2 hours.", `<span class="switch"><input type="checkbox" role="switch" id="breaksOn" aria-label="Break reminders" ${breaksOn ? "checked" : ""}><span class="slider"></span></span>`)}
    </div></section>`;
}

const isLocalBuild = v => /-\d+-g[0-9a-f]+|-dirty$/.test(v || "");

function aboutHTML() {
  const v = state.meta?.version || "", u = state.update;
  const sub = isLocalBuild(v) ? "Local build. The Mac app won't replace it with a release unless you choose Check for Updates in the menu bar."
    : u?.available ? `Version ${esc(u.latest)} is available.` : "";
  return `<section class="set-sec"><h3>About</h3><div class="set-list">
      ${setRow(`Khinetic ${esc(v)}`, sub, u?.can_check ? `<button type="button" id="checkUpdate">Check for updates</button>` : "")}
      ${setRow("Before an update", "Khinetic saves a copy of your data before a new version opens it.", `<a class="set-link" href="#/settings/backups">See backups</a>`)}
    </div></section>`;
}

function notifyRowHTML(row) {
  if (!("Notification" in window) || document.documentElement.classList.contains("native-mac")) return "";
  const p = Notification.permission;
  const text = p === "granted" ? "On. You'll hear when an agent finishes or replies." : p === "denied" ? "Blocked. Turn them on in the browser's site settings." : "Hear when an agent finishes or replies.";
  return row("Notifications", text, p === "default" ? `<button type="button" id="notifyOn">Turn on</button>` : "");
}

function bindAppearance(el, redraw) {
  const save = (k, v) => { try { localStorage.setItem(k, v); } catch {} };
  $$("[data-theme]", el).forEach(b => b.onclick = () => { save("theme", b.dataset.theme); window.applyTheme(); redraw(); drawProjectList(); drawRecent(); });
  $$("[data-mode]", el).forEach(b => b.onclick = () => { save("mode", b.dataset.mode); window.applyTheme(); redraw(); });
  $$("[data-font]", el).forEach(b => b.onclick = () => { save("font", b.dataset.font); window.applyTheme(); redraw(); });
  $$("[data-size]", el).forEach(b => b.onclick = () => { save("textSize", b.dataset.size); window.applyTheme(); redraw(); });
  if ($("[data-size]", el)) addEventListener("zoom-off", redraw, { once: true });
  const texture = $("#textureOn", el);
  if (texture) texture.onchange = () => { save("texture", texture.checked ? "on" : "off"); window.applyTheme(); };
  const snowOn = $("#snowOn", el);
  if (snowOn) snowOn.onchange = () => window.snow.set(snowOn.checked);
  const breaks = $("#breaksOn", el);
  if (breaks) breaks.onchange = () => { save("breaks", breaks.checked ? "on" : "off"); window.drawBreaks(); };
  const notify = $("#notifyOn", el);
  if (notify) notify.onclick = async () => {
    const p = await Notification.requestPermission();
    toast(p === "granted" ? "You'll get a notification when an agent finishes or replies" : "Notifications are off. You can turn them on in the browser's site settings.", p === "granted" ? "ok" : "err");
    redraw();
  };
  const check = $("#checkUpdate", el);
  if (check) check.onclick = async () => {
    check.disabled = true;
    check.textContent = "Checking…";
    const u = await api("POST", "/api/update/check").catch(err => { toast(err.message, "err"); return null; });
    if (u) {
      loadUpdate(u);
      toast(u.available ? `Khinetic ${u.latest} is available` : `You're on the latest version (${u.current})`, "ok");
    }
    redraw();
  };
}

const SET_PANELS = [["appearance", "Appearance"], ["reminders", "Reminders"], ["claude", "Claude"], ["backups", "Backups"], ["about", "About"]];

function generalView(panel) {
  const cur = SET_PANELS.some(([k]) => k === panel) ? panel : "appearance";
  const box = { appearance: "genGrid", reminders: "remSec", claude: "keySec", backups: "dataSec", about: "aboutSec" };
  $("#main").innerHTML = `${settingsHead("settings")}<div class="set-layout">
    <nav class="set-nav" aria-label="General settings">${SET_PANELS.map(([k, l]) => `<a href="#/settings/${k}" data-panel="${k}" class="${k === cur ? "on" : ""}" ${k === cur ? 'aria-current="page"' : ""}>${l}</a>`).join("")}</nav>
    <div class="set-panels">${SET_PANELS.map(([k]) => `<div class="set-page" id="${box[k]}" ${k === cur ? "" : "hidden"}></div>`).join("")}</div></div>`;
  for (const [id, html] of [["genGrid", appearanceHTML], ["remSec", remindersHTML], ["aboutSec", aboutHTML]]) {
    const el = $("#" + id);
    const draw = () => { el.innerHTML = html(); bindAppearance(el, draw); };
    draw();
  }
  apiKeySection($("#keySec"));
  dataSection($("#dataSec"));
}

const KEY_MODES = [
  ["subscription", "Subscription only", "Agents use your Claude Code login. The key is kept but not used."],
  ["on_limit", "Switch when the limit is hit", "When your subscription hits its limit, the message runs again once on the key. The next message tries your subscription again."],
  ["always", "API key always", "Every message runs on the key and is billed to it."],
];

async function apiKeySection(box) {
  const k = await api("GET", "/api/api-key").catch(() => null);
  if (!box.isConnected) return;
  if (!k) { box.innerHTML = `<p class="muted">Couldn't load the API key settings. Open this page again to retry.</p>`; return; }
  box.innerHTML = `<section class="set-sec"><h3>API key</h3>
    <p class="set-intro">Agents use your Claude Code login. Add an API key from the Claude Console to keep working when you hit your limit.</p>
    <div class="set-list">
      ${k.set ? setRow(`Saved key <code>${esc(k.hint)}</code>`, "Stays on this Mac in <code>~/.khinetic</code>. Not included in backups.", `<button type="button" id="keyRemove">Remove</button>`) : ""}
      <form class="set-row" id="keyForm"><span><b>${k.set ? "Replace the key" : "Add a key"}</b><small>${k.set ? "The new key is used from the next message." : "Starts with sk-ant-. Stays on this Mac, not included in backups."}</small></span>
        <span class="set-field"><input type="password" id="apiKey" autocomplete="off" spellcheck="false" placeholder="sk-ant-…" aria-label="Claude API key"><button class="primary">Save</button></span></form>
    </div></section>
    ${k.set ? `<section class="set-sec"><h3 id="keyModeLabel">When to use the key</h3>
      <div class="set-list" role="radiogroup" aria-labelledby="keyModeLabel">${KEY_MODES.map(([v, l, d]) => `<label class="set-row set-pick"><input type="radio" name="keyMode" value="${v}" ${v === k.mode ? "checked" : ""}><span><b>${l}</b><small>${d}</small></span></label>`).join("")}</div></section>` : ""}`;
  $$("[name=keyMode]", box).forEach(r => r.onchange = async () => {
    try { await api("PUT", "/api/api-key/mode", { mode: r.value }); toast("Saved", "ok"); } catch (err) { toast(err.message); apiKeySection(box); }
  });
  $("#keyForm", box).onsubmit = async e => {
    e.preventDefault();
    const key = $("#apiKey", box).value.trim();
    if (!key) { toast("Paste your API key first"); return; }
    try { await api("PUT", "/api/api-key", { key }); toast("API key saved", "ok"); apiKeySection(box); } catch (err) { toast(err.message); }
  };
  const rm = $("#keyRemove", box);
  if (rm) rm.onclick = async () => {
    try { await api("DELETE", "/api/api-key"); toast("API key removed. Agents use your Claude Code login.", "ok"); apiKeySection(box); } catch (err) { toast(err.message); }
  };
}

const BACKUP_KIND = { auto: "Automatic", manual: "Made by you", safety: "Before a restore", imported: "From a file", upgrade: "Before an update" };
const BACKUPS_SHOWN = 5;

function contentsText(sum) {
  if (!sum) return "";
  const names = sum.projects.length > 3 ? `${sum.projects.slice(0, 3).join(", ")} +${sum.projects.length - 3}` : sum.projects.join(", ") || "No projects";
  return `${names} · ${sum.chats} chat${sum.chats === 1 ? "" : "s"} · ${sum.messages.toLocaleString()} message${sum.messages === 1 ? "" : "s"}`;
}

const muchLess = (sum, now) => !!(sum && now && now.messages >= 20 && sum.messages < now.messages / 2);

function sizeText(n) {
  return n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`;
}

async function dataSection(box) {
  const d = await api("GET", "/api/backups").catch(() => null);
  if (!box.isConnected) return;
  if (!d) { box.innerHTML = ""; return; }
  const latest = d.items[0];
  const pending = d.pending_restore;
  const when = x => new Date(x.at).toLocaleString([], { dateStyle: "medium", timeStyle: "short" });
  const native = document.documentElement.classList.contains("native-mac") || navigator.platform.startsWith("Mac");
  $(".set-nav [data-panel=backups]")?.classList.toggle("flag", !!(d.error || pending || d.copy.error));
  const showAll = box.dataset.all === "1";
  box.innerHTML = `<section class="set-sec data-sec"><h3>Backups</h3>
    ${d.error ? `<p class="data-err">${svg(ICON.warn, 14)}The last backup failed: ${esc(d.error)}</p>` : ""}
    ${pending ? `<div class="data-pending">${svg(ICON.retry, 15)}<span><b>Restore waiting.</b> Restart Khinetic to restore the copy from ${esc(when(d.items.find(x => x.name === pending) || { at: "" }))}. Your current data is saved first.</span><button type="button" id="restoreCancel">Cancel</button><button type="button" class="primary" id="restoreRestart">Restart now</button></div>` : ""}
    <div class="set-list">
      ${setRow(latest ? `Last copy ${esc(ago(latest.at))}` : "No copies yet", d.current ? `<span class="data-now">Now: ${esc(contentsText(d.current))}</span>` : "", `<button type="button" class="primary" id="backupNow">Back up now</button>`)}
      ${setRow("Backup folder", `<code>${esc(d.dir.replace(/^\/Users\/[^/]+/, "~"))}</code>`, native ? `<button type="button" id="backupReveal">Show in Finder</button>` : "")}
      ${copyRowHTML(d)}
      ${setRow("Restore from a file", "Use a backup from another Mac or folder.", `<button type="button" id="backupImport">Choose file…</button><input type="file" id="backupFile" accept=".db,.zip" hidden>`)}
    </div>
    <details class="set-more"><summary>What is copied, and how long it is kept</summary><p>Khinetic copies your projects, chats, cards, settings and attached files when it starts and once a day. It keeps up to ${d.keep.recent} copies from the last day, one for each of the last ${d.keep.daily} days and ${d.keep.weekly} weeks, your last ${d.keep.manual} manual copies, and the copies made before the last ${d.keep.update} updates. If your data shrinks during a day, the fullest copy of that day is kept too.</p></details>
    </section>
    ${d.items.length ? `<section class="set-sec data-sec"><h3>Copies (${d.items.length})</h3><ol class="set-list backup-list">${d.items.map((x, i) => `<li class="set-row ${x.name === pending ? "bk-pending" : ""}" ${i >= BACKUPS_SHOWN && !showAll && x.name !== pending ? "hidden" : ""}>
      <span class="bk-when"><b>${esc(when(x))}</b><small>${esc(BACKUP_KIND[x.kind] || x.kind)} · ${esc(sizeText(x.size))}</small>${x.summary ? `<small class="bk-has">${esc(contentsText(x.summary))}${muchLess(x.summary, d.current) ? ` <em class="bk-less">${svg(ICON.warn, 12)}Much less than now</em>` : ""}</small>` : ""}</span>
      <button type="button" data-restore="${esc(x.name)}" ${x.name === pending ? "disabled" : ""}>${x.name === pending ? "Waiting" : "Restore"}</button></li>`).join("")}</ol>
      ${d.items.length > BACKUPS_SHOWN && !showAll ? `<button type="button" class="set-all" id="backupAll">Show all ${d.items.length}</button>` : ""}</section>` : ""}`;
  const all = $("#backupAll", box);
  if (all) all.onclick = () => { box.dataset.all = "1"; $$(".backup-list li", box).forEach(li => { li.hidden = false; }); all.remove(); };
  $("#backupNow", box).onclick = async e => {
    e.currentTarget.disabled = true;
    if (await attempt(() => api("POST", "/api/backups"))) toast("Backup saved", "ok");
    dataSection(box);
  };
  const rv = $("#backupReveal", box);
  if (rv) rv.onclick = () => attempt(() => api("POST", "/api/backups/reveal"));
  const setCopy = async dir => {
    const r = await attempt(() => api("PUT", "/api/backups/settings", { copy_to: dir }));
    if (r) { toast(dir ? "Extra copy turned on. Copying now…" : "Extra copy turned off", "ok"); setTimeout(() => box.isConnected && dataSection(box), dir ? 1500 : 0); }
  };
  const ci = $("#copyICloud", box);
  if (ci) ci.onclick = () => setCopy(d.icloud);
  const cp = $("#copyPick", box);
  if (cp) cp.onclick = async () => {
    cp.disabled = true;
    const r = await attempt(() => api("POST", "/api/pick-folder", { start: d.copy_to || "", prompt: "Choose where to keep an extra copy of your backups" }));
    cp.disabled = false;
    if (r && r.path) setCopy(r.path);
  };
  const co = $("#copyOff", box);
  if (co) co.onclick = () => setCopy("");
  const rr = $("#restoreRestart", box);
  if (rr) rr.onclick = () => restartToRestore(box, rr);
  const rc = $("#restoreCancel", box);
  if (rc) rc.onclick = async () => { if (await attempt(() => api("DELETE", "/api/backups/restore"))) { toast("Restore cancelled", "ok"); dataSection(box); } };
  const askRestore = async x => {
    const compare = x.summary ? `This copy: ${contentsText(x.summary)}.${d.current ? ` Now: ${contentsText(d.current)}.` : ""}${muchLess(x.summary, d.current) ? " This copy has much less than you have now." : ""} ` : "";
    const ok = await askConfirm({
      title: `Restore the copy from ${when(x)}?`,
      body: `${compare}Everything will go back to how it was in this copy: projects, chats, cards, schedules and settings. Your current data is saved as a copy first, so you can undo this. Khinetic restarts for a few seconds to do it; agents that are working are stopped.`,
      ok: "Restore and restart", danger: true,
    });
    if (!ok) return;
    if (await attempt(() => api("POST", `/api/backups/${encodeURIComponent(x.name)}/restore`))) restartToRestore(box);
  };
  $$("[data-restore]", box).forEach(b => b.onclick = () => askRestore(d.items.find(y => y.name === b.dataset.restore)));
  const fileIn = $("#backupFile", box);
  $("#backupImport", box).onclick = () => fileIn.click();
  fileIn.onchange = async () => {
    const file = fileIn.files[0];
    fileIn.value = "";
    if (!file) return;
    const btn = $("#backupImport", box);
    btn.disabled = true;
    btn.textContent = "Reading…";
    const r = await attempt(async () => {
      const res = await fetch("/api/backups/import", { method: "POST", body: file });
      if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
      return res.json();
    });
    if (!box.isConnected) return;
    if (!r) { dataSection(box); return; }
    toast(`Added the copy from ${file.name}${r.files ? ` with ${r.files} attached file${r.files === 1 ? "" : "s"}` : ""}`, "ok");
    await dataSection(box);
    askRestore(r.backup);
  };
}

async function restartToRestore(box, btn) {
  if (btn) btn.disabled = true;
  if (!await attempt(() => api("POST", "/api/backups/restart"))) { if (box.isConnected) dataSection(box); return; }
  toast("Restarting Khinetic to restore…", "ok");
  const end = Date.now() + 60000;
  const t = setInterval(async () => {
    const d = await fetch("/api/backups").then(x => x.ok ? x.json() : null).catch(() => null);
    if (d && !d.pending_restore) { clearInterval(t); location.reload(); }
    else if (Date.now() > end) { clearInterval(t); toast("Khinetic did not restart. Quit and reopen it to finish restoring."); if (box.isConnected) dataSection(box); }
  }, 1000);
}

function copyRowHTML(d) {
  if (!d.copy_to) return setRow("Extra copy", "Keep a second set somewhere else, like iCloud Drive, in case this Mac is lost or its disk fails.",
    `<span class="copy-acts">${d.icloud ? `<button type="button" id="copyICloud">Use iCloud Drive</button>` : ""}<button type="button" id="copyPick">Choose folder…</button></span>`, "copy-row");
  const where = `${d.copy_to.replace(/^\/Users\/[^/]+/, "~")}/${d.copy_folder}`;
  const pretty = d.icloud && d.copy_to === d.icloud ? `iCloud Drive/${d.copy_folder}` : where;
  const st = d.copy.error ? `<span class="copy-err">${svg(ICON.warn, 13)}The last copy failed: ${esc(d.copy.error)}</span>` : d.copy.at ? `Copied ${esc(ago(d.copy.at))}` : "Copied with each new backup";
  return setRow(`Extra copy in <code>${esc(pretty)}</code>`, st, `<span class="copy-acts"><button type="button" id="copyPick">Change…</button><button type="button" id="copyOff">Turn off</button></span>`, "copy-row on");
}

const TINTS = ["var(--accent-soft)", "var(--lead-soft)", "var(--qa-soft)", "var(--pm-soft)", "var(--helper-soft)", "var(--qapm-soft)"];

function greeting(d = new Date()) {
  const h = d.getHours();
  return h < 5 ? "Working late" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function homeNowHTML(rooms) {
  const from = key => rooms.flatMap(r => r[key].map(a => ({ r, a })));
  const live = from("agents").filter(x => x.a.state === "working");
  const recent = from("chats").filter(x => x.a.state !== "working").sort((x, y) => (y.a.updated_at || "").localeCompare(x.a.updated_at || "")).slice(0, Math.max(0, 4 - live.length));
  const tile = ({ r, a }) => {
    const working = a.state === "working";
    return `<a class="resume${working ? " live" : ""} ${pc(a.agent)}" href="#/p/${r.id}/chat/${a.session_id}" data-sid="${a.session_id}">
      ${chatIcon(a.session_id, a.agent, "lg" + (working ? " live" : ""), a.icon)}
      <span class="home-txt"><b>${esc(a.title)}</b><span>${esc(persona(a.agent).name)} · ${esc(r.name)}</span>
      <span class="resume-state">${working ? `<i class="resume-dot" aria-hidden="true"></i>${esc(a.activity || "thinking")}` : "idle " + ago(a.updated_at)}</span></span>
      ${working ? `<span class="home-time">${dur(a.seconds)}</span>` : ""}
    </a>`;
  };
  if (!live.length && !recent.length) return `<h2>Jump back in</h2><p class="home-quiet">No chats yet. Ask the Lead to get started.</p>`;
  const head = live.length ? `<h2>Working now <span class="count live">${live.length}</span></h2>` : `<h2>Jump back in</h2>`;
  return `${head}<div class="resume-grid">${[...live, ...recent].map(tile).join("")}</div>`;
}

function homeNeedsHTML(items) {
  if (!items) return "";
  const row = ({ r, c }) => {
    const bug = c.kind === "bug" && c.column !== "qa";
    return `<div class="home-row need">
      <span class="need-ic ${bug ? "bug" : "ready"}" aria-hidden="true">${svg(bug ? ICON.warn : ICON.check, 16)}</span>
      <button type="button" class="home-txt need-open" data-pid="${r.id}" data-cid="${c.id}" title="Open card #${c.id}"><b>${esc(c.title)}</b><span>${esc(r.name)} · ${bug ? "open bug" : "ready for review"} · <time datetime="${esc(c.updated_at)}" title="${esc(new Date(c.updated_at).toLocaleString())}">${ago(c.updated_at)}</time></span></button>
      <button type="button" class="${bug ? "" : "primary"}" data-pid="${r.id}" data-cid="${c.id}" tabindex="-1">${bug ? "Look" : "Review"}</button>
    </div>`;
  };
  const head = `<h2>Needs you <span class="count ${items.length ? "need" : ""}">${items.length}</span></h2>`;
  if (!items.length) return `<p class="home-clear">${svg(ICON.check, 15)}All clear. Nothing needs you right now.</p>`;
  const more = items.length > 5 ? `<a class="home-more" href="#/floor/qa">See all ${items.length}</a>` : "";
  return head + items.slice(0, 5).map(row).join("") + more;
}

const PROJ_STAGES = [["todo", "to do"], ["doing", "doing"], ["qa", "review"], ["done", "done"]];

function homeProjectHTML(r, i) {
  const c = r.counts, n = r.agents.filter(a => a.state === "working").length;
  const total = PROJ_STAGES.reduce((t, [k]) => t + (c[k] || 0), 0);
  const pct = total ? Math.round((c.done || 0) * 100 / total) : 0;
  return `<a class="proj-tile" href="#/p/${r.id}/overview" style="--tint:${TINTS[i % TINTS.length]}">
    <span class="proj-top"><span class="proj-emoji${projDef(r)}" aria-hidden="true">${projIcon(r)}</span><span class="proj-name"><b>${esc(r.name)}</b><small>${total ? `${pct}% done · ${total} card${total > 1 ? "s" : ""}` : "No cards yet"}</small></span><span class="pill ${n ? "live" : ""}">${n ? `${n} busy` : "resting"}</span></span>
    <span class="proj-bar" role="img" aria-label="${PROJ_STAGES.map(([k, l]) => `${c[k] || 0} ${l}`).join(", ")}">${total ? PROJ_STAGES.filter(([k]) => c[k]).map(([k]) => `<i class="st-${k}" style="flex:${c[k]}"></i>`).join("") : ""}</span>
    <span class="proj-legend">${PROJ_STAGES.map(([k, l]) => `<span class="${c[k] ? "" : "zero"}"><i class="st-${k}"></i><b>${c[k] || 0}</b>${l}</span>`).join("")}</span>
    ${c.bugs ? `<span class="proj-bugs">${svg(ICON.warn, 13)}${c.bugs} open bug${c.bugs > 1 ? "s" : ""}</span>` : ""}
  </a>`;
}

const NOTE_W = 210, NOTE_H = 150, NOTE_GAP = 18, NOTE_EDGE = 18;
const NOTE_COLORS = ["yellow", "pink", "blue", "green", "purple"];
const noteColor = x => NOTE_COLORS.includes(x.color) ? x.color : NOTE_COLORS[x.id % NOTE_COLORS.length];
const noteTilt = x => ((x.id * 37) % 7 - 3) * .45;

const NOTE_MIN_W = 160, NOTE_MAX_W = 720, NOTE_MIN_H = 110, NOTE_MAX_H = 900;

function layoutNotes(notes, width) {
  const step = NOTE_W + NOTE_GAP;
  const cols = Math.max(1, Math.floor((width - NOTE_EDGE * 2 + NOTE_GAP) / step));
  const pos = new Map(), taken = [];
  for (const n of notes) {
    if (n.x < 0) continue;
    const p = { x: Math.max(0, Math.min(n.x, width - n.w - NOTE_EDGE)), y: n.y };
    pos.set(n.id, p);
    taken.push({ ...p, w: n.w, h: n.h });
  }
  const hit = (x, y, w, h) => taken.find(r => x < r.x + r.w + NOTE_GAP && r.x < x + w + NOTE_GAP && y < r.y + r.h + NOTE_GAP && r.y < y + h + NOTE_GAP);
  for (const n of notes) {
    if (n.x >= 0) continue;
    let best = null;
    for (let c = 0; c < cols; c++) {
      const x = NOTE_EDGE + c * step;
      if (c > 0 && x + n.w > width - NOTE_EDGE) break;
      let y = NOTE_EDGE, r;
      while ((r = hit(x, y, n.w, n.h))) y = r.y + r.h + NOTE_GAP;
      if (!best || y < best.y) best = { x, y };
    }
    pos.set(n.id, best);
    taken.push({ ...best, w: n.w, h: n.h });
  }
  return pos;
}

const PAD_MIN_W = 320, PAD_LEFT_MIN = 332;

function padResizer(split, grip, pad) {
  const apply = w => {
    if (w) split.style.setProperty("--pad-w", `min(${w}px, calc(100% - ${PAD_LEFT_MIN}px))`);
    else split.style.removeProperty("--pad-w");
  };
  const clamp = w => Math.round(Math.max(PAD_MIN_W, Math.min(split.clientWidth - PAD_LEFT_MIN, w)));
  const keep = w => { try { w ? localStorage.setItem("padWidth", w) : localStorage.removeItem("padWidth"); } catch {} };
  let saved = 0;
  try { saved = +localStorage.getItem("padWidth") || 0; } catch {}
  apply(saved);
  let drag = null;
  grip.addEventListener("pointerdown", e => {
    if (e.button !== 0) return;
    e.preventDefault();
    grip.setPointerCapture(e.pointerId);
    drag = { sx: e.clientX, w: pad.offsetWidth };
    split.classList.add("pad-resizing");
  });
  grip.addEventListener("pointermove", e => {
    if (!drag) return;
    drag.now = clamp(drag.w - (e.clientX - drag.sx));
    apply(drag.now);
  });
  const end = () => {
    if (!drag) return;
    if (drag.now) keep(drag.now);
    drag = null;
    split.classList.remove("pad-resizing");
  };
  grip.addEventListener("pointerup", end);
  grip.addEventListener("pointercancel", end);
  grip.addEventListener("dblclick", () => { apply(0); keep(0); });
  grip.addEventListener("keydown", e => {
    const d = { ArrowLeft: 1, ArrowRight: -1 }[e.key];
    if (!d) return;
    e.preventDefault();
    const w = clamp(pad.offsetWidth + d * (e.shiftKey ? 80 : 20));
    apply(w);
    keep(w);
  });
}

function stickyPad(el) {
  let items = [], stale = false, drag = null, swallowClick = false;
  const save = (method, path, body) => api(method, path, body).catch(err => { toast(err.message || "Couldn't save the note"); load(); });
  const noteHTML = x => `<div tabindex="0" aria-label="Note: ${esc(x.text)}. Arrow keys move it." class="note c-${noteColor(x)}${x.done ? " done" : ""}${x.h ? " sized" : ""}" data-id="${x.id}" style="--tilt:${noteTilt(x)}deg${x.w ? `;width:${x.w}px` : ""}${x.h ? `;height:${x.h}px` : ""}">
      <div class="note-top">
        <button type="button" class="note-box" role="checkbox" aria-checked="${x.done}" aria-label="${x.done ? "Uncheck" : "Check"} ${esc(x.text)}"></button>
        <span class="note-tools">
          <button type="button" class="note-color" aria-label="Change colour of ${esc(x.text)}" title="Change colour"><i></i></button>
          <button type="button" class="note-bell${x.remind_at ? " on" : ""}" aria-label="Remind me about ${esc(x.text)}" title="Remind me">${svg(ICON.bell, 14)}</button>
          <button type="button" class="note-del" aria-label="Tear off ${esc(x.text)}" title="Tear off">${svg(ICON.x, 14)}</button>
        </span>
      </div>
      <div class="note-text" contenteditable="plaintext-only" spellcheck="false" autocorrect="off" autocapitalize="off" enterkeyhint="done">${esc(x.text)}</div>
      ${x.remind_at && !x.done ? `<button type="button" class="note-when${x.reminded ? " due" : ""}" title="Change reminder">${svg(ICON.bell, 12)}${esc(stamp(x.remind_at))}</button>` : ""}
      <span class="note-size" title="Drag to resize. Double-click to reset." aria-hidden="true"></span>
    </div>`;
  const draw = () => {
    const open = items.filter(x => !x.done).length, done = items.length - open;
    el.innerHTML = `<header class="pad-head">
        <h2 id="padHead">Notes</h2>${items.length ? `<span class="pad-count">${open ? `${open} to do` : "all done"}</span>` : ""}
        <span class="pad-acts">${items.length > 1 ? `<button type="button" id="padTidy" title="Line the notes up again">Tidy</button>` : ""}${done ? `<button type="button" id="padClear">Tear off done</button>` : ""}${items.length ? `<button type="button" id="padAll" class="pad-all">Clear all</button>` : ""}</span>
      </header>
      <div class="pad-compose"><textarea id="padInput" rows="1" maxlength="500" placeholder="Write a note and press Enter…" aria-label="New note. Enter saves, Shift+Enter starts a new line." autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"></textarea></div>
      <div class="pad-board" id="padBoard"><div class="pad-canvas">${items.map(noteHTML).join("")}${items.length ? "" : `<p class="pad-empty">No notes yet. Write one above, or double-click anywhere here.</p>`}</div></div>`;
    place();
  };
  const place = () => {
    const board = $("#padBoard", el), canvas = board && $(".pad-canvas", board);
    if (!canvas) return;
    const width = board.clientWidth, sizes = new Map(), widths = new Map();
    $$(".note", canvas).forEach(n => {
      const w = Math.min(n.offsetWidth, Math.max(NOTE_MIN_W, width - NOTE_EDGE * 2));
      if (w < n.offsetWidth) n.style.width = w + "px";
      widths.set(+n.dataset.id, w);
      sizes.set(+n.dataset.id, Math.max(NOTE_MIN_H, n.offsetHeight));
    });
    const pos = layoutNotes(items.map(x => ({ id: x.id, x: x.x ?? -1, y: x.y ?? -1, w: widths.get(x.id) || NOTE_W, h: sizes.get(x.id) || NOTE_H })), width);
    let bottom = 0;
    $$(".note", canvas).forEach(n => {
      const p = pos.get(+n.dataset.id);
      if (!p) return;
      n.style.left = p.x + "px";
      n.style.top = p.y + "px";
      bottom = Math.max(bottom, p.y + sizes.get(+n.dataset.id));
    });
    canvas.style.height = Math.max(board.clientHeight, bottom + NOTE_H + NOTE_EDGE) + "px";
  };
  const find = node => items.find(x => x.id === +node.closest("[data-id]")?.dataset.id);
  const load = async () => {
    let next;
    try { next = await api("GET", "/api/sticky"); } catch { next = []; }
    if (!el.isConnected || JSON.stringify(next) === JSON.stringify(items)) return;
    items = next;
    draw();
  };
  const reload = () => {
    if (drag || el.contains(document.activeElement)) { stale = true; return; }
    load();
  };
  const settle = () => { if (stale && !drag && !el.contains(document.activeElement)) { stale = false; setTimeout(load, 0); } };
  el.addEventListener("focusout", e => { if (!el.contains(e.relatedTarget)) settle(); });
  const add = async (text, at) => {
    try { items.push(await api("POST", "/api/sticky", { text, ...at })); } catch (err) { toast(err.message || "Couldn't save the note"); }
    draw();
  };
  const clearAll = async () => {
    const n = items.length;
    if (!(await askConfirm({ title: "Clear all notes?", body: `All ${n} note${n === 1 ? "" : "s"} will be thrown away. This can't be undone.`, ok: "Clear all", danger: true }))) return;
    items = [];
    draw();
    save("POST", "/api/sticky/clear", { all: true });
  };
  const setReminder = (x, at) => {
    x.remind_at = at;
    x.reminded = false;
    draw();
    save("PATCH", `/api/sticky/${x.id}`, { remind_at: at });
    if (at) toast(`Reminder set for ${stamp(at)}`, "ok");
  };
  const draft = (left, top) => {
    const canvas = $(".pad-canvas", el);
    $(".pad-empty", canvas)?.remove();
    const d = htmlEl(`<div class="note note-draft c-${NOTE_COLORS[items.length % NOTE_COLORS.length]}" style="left:${left}px;top:${top}px"><div class="note-text" contenteditable="plaintext-only" spellcheck="false" aria-label="New note" data-placeholder="Write something…"></div></div>`);
    canvas.append(d);
    const t = $(".note-text", d);
    t.focus();
    let done = false;
    const finish = keep => {
      if (done) return;
      done = true;
      const text = t.innerText.trim();
      d.remove();
      if (keep && text) add(text, { x: Math.round(left), y: Math.round(top), color: d.className.match(/c-(\w+)/)[1] });
      else if (!items.length) draw();
    };
    t.addEventListener("keydown", e => {
      if (e.isComposing) return;
      if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); finish(true); }
      else if (e.key === "Escape") { e.preventDefault(); finish(false); }
    });
    t.addEventListener("blur", () => finish(true));
  };
  el.addEventListener("click", e => {
    if (swallowClick) { swallowClick = false; e.preventDefault(); return; }
    const box = e.target.closest(".note-box"), del = e.target.closest(".note-del"), bell = e.target.closest(".note-bell, .note-when"), color = e.target.closest(".note-color");
    if (bell) {
      const x = find(bell), r = bell.getBoundingClientRect();
      remindMenu(x.remind_at, r.left, r.bottom + 6, at => setReminder(x, at));
    } else if (box) {
      const x = find(box);
      x.done = !x.done;
      draw();
      save("PATCH", `/api/sticky/${x.id}`, { done: x.done });
    } else if (color) {
      const x = find(color);
      x.color = NOTE_COLORS[(NOTE_COLORS.indexOf(noteColor(x)) + 1) % NOTE_COLORS.length];
      draw();
      save("PATCH", `/api/sticky/${x.id}`, { color: x.color });
    } else if (del) {
      const x = find(del);
      items = items.filter(y => y !== x);
      draw();
      save("DELETE", `/api/sticky/${x.id}`);
    } else if (e.target.closest("#padClear")) {
      items = items.filter(x => !x.done);
      draw();
      save("POST", "/api/sticky/clear");
    } else if (e.target.closest("#padTidy")) {
      items.forEach(x => { x.x = -1; x.y = -1; });
      draw();
      save("POST", "/api/sticky/tidy");
    } else if (e.target.closest("#padAll")) {
      clearAll();
    }
  });
  el.addEventListener("dblclick", e => {
    const grip = e.target.closest(".note-size");
    if (grip) {
      const x = find(grip);
      x.w = 0;
      x.h = 0;
      draw();
      save("PATCH", `/api/sticky/${x.id}`, { w: 0, h: 0 });
      return;
    }
    if (e.target.closest(".note") || !e.target.closest(".pad-canvas, .pad-board")) return;
    const canvas = $(".pad-canvas", el), r = canvas.getBoundingClientRect();
    const maxX = Math.max(NOTE_EDGE, canvas.clientWidth - NOTE_W - NOTE_EDGE);
    draft(Math.min(maxX, Math.max(0, e.clientX - r.left - NOTE_W / 2)), Math.max(0, e.clientY - r.top - 20));
  });
  el.addEventListener("pointerdown", e => {
    const grip = e.target.closest(".note-size");
    if (grip && e.button === 0) {
      const n = grip.closest(".note");
      e.preventDefault();
      grip.setPointerCapture(e.pointerId);
      drag = { n, id: +n.dataset.id, sx: e.clientX, sy: e.clientY, w: n.offsetWidth, h: n.offsetHeight, resize: true, moved: false };
      return;
    }
    const n = e.target.closest(".note:not(.note-draft)");
    if (!n || e.button !== 0 || e.target.closest("button") || (e.target.closest(".note-text") && document.activeElement === e.target.closest(".note-text"))) return;
    drag = { n, id: +n.dataset.id, sx: e.clientX, sy: e.clientY, x: n.offsetLeft, y: n.offsetTop, moved: false };
  });
  el.addEventListener("pointermove", e => {
    if (!drag) return;
    const dx = e.clientX - drag.sx, dy = e.clientY - drag.sy;
    if (drag.resize) {
      e.preventDefault();
      if (!drag.moved) { drag.moved = true; drag.n.classList.add("resizing", "sized"); }
      const canvas = drag.n.parentElement, room = canvas.clientWidth - drag.n.offsetLeft - NOTE_EDGE;
      drag.width = Math.round(Math.max(NOTE_MIN_W, Math.min(NOTE_MAX_W, room, drag.w + dx)));
      drag.height = Math.round(Math.max(NOTE_MIN_H, Math.min(NOTE_MAX_H, drag.h + dy)));
      drag.n.style.width = drag.width + "px";
      drag.n.style.height = drag.height + "px";
      const need = drag.n.offsetTop + drag.height + NOTE_H;
      if (canvas.offsetHeight < need) canvas.style.height = need + "px";
      return;
    }
    if (!drag.moved) {
      if (Math.hypot(dx, dy) < 5) return;
      drag.moved = true;
      drag.n.setPointerCapture(e.pointerId);
      drag.n.classList.add("dragging");
      getSelection().removeAllRanges();
      if (drag.n.contains(document.activeElement)) document.activeElement.blur();
    }
    e.preventDefault();
    const canvas = drag.n.parentElement, maxX = Math.max(0, canvas.clientWidth - drag.n.offsetWidth);
    drag.left = Math.round(Math.min(maxX, Math.max(0, drag.x + dx)));
    drag.top = Math.round(Math.max(0, drag.y + dy));
    drag.n.style.left = drag.left + "px";
    drag.n.style.top = drag.top + "px";
    const need = drag.top + drag.n.offsetHeight + NOTE_H;
    if (canvas.offsetHeight < need) canvas.style.height = need + "px";
  });
  const drop = () => {
    if (!drag) return;
    const d = drag;
    drag = null;
    if (!d.moved) return settle();
    swallowClick = true;
    setTimeout(() => { swallowClick = false; }, 0);
    d.n.classList.remove("dragging", "resizing");
    const x = items.find(y => y.id === d.id);
    if (x && d.resize) {
      x.w = d.width;
      x.h = d.height;
      save("PATCH", `/api/sticky/${x.id}`, { w: x.w, h: x.h });
      place();
    } else if (x) {
      x.x = d.left;
      x.y = d.top;
      items = [...items.filter(y => y !== x), x];
      d.n.parentElement.append(d.n);
      save("PATCH", `/api/sticky/${x.id}`, { x: x.x, y: x.y });
    }
    settle();
  };
  el.addEventListener("pointerup", drop);
  el.addEventListener("pointercancel", drop);
  let nudgeSave = null;
  el.addEventListener("keydown", e => {
    if (e.isComposing) return;
    const arrow = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (arrow && e.target.classList.contains("note") && !e.metaKey && !e.altKey) {
      e.preventDefault();
      const n = e.target, x = find(n), step = e.shiftKey ? 50 : 10, canvas = n.parentElement;
      x.x = Math.round(Math.max(0, Math.min(canvas.clientWidth - n.offsetWidth, n.offsetLeft + arrow[0] * step)));
      x.y = Math.round(Math.max(0, n.offsetTop + arrow[1] * step));
      n.style.left = x.x + "px";
      n.style.top = x.y + "px";
      clearTimeout(nudgeSave);
      nudgeSave = setTimeout(() => save("PATCH", `/api/sticky/${x.id}`, { x: x.x, y: x.y }), 400);
      return;
    }
    if (e.target.id === "padInput" && e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      const text = e.target.value.trim();
      if (!text) return;
      e.target.value = "";
      add(text).then(() => $("#padInput", el)?.focus());
    } else if (e.target.classList.contains("note-text") && !e.target.closest(".note-draft")) {
      if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); e.target.blur(); }
      else if (e.key === "Escape") { e.preventDefault(); e.target.textContent = find(e.target).text; e.target.blur(); }
    }
  });
  el.addEventListener("input", e => {
    if (e.target.id === "padInput") {
      e.target.style.height = "auto";
      e.target.style.height = e.target.scrollHeight + "px";
    } else if (e.target.classList.contains("note-text") && !e.target.closest(".note-draft")) place();
  });
  el.addEventListener("focusout", e => {
    if (!e.target.classList.contains("note-text") || e.target.closest(".note-draft")) return;
    const x = find(e.target), text = e.target.innerText.split("\n").map(l => l.replace(/\s+/g, " ").trim()).filter(Boolean).join("\n");
    if (!x || text === x.text) return;
    if (!text) { e.target.textContent = x.text; return; }
    x.text = text;
    save("PATCH", `/api/sticky/${x.id}`, { text });
  });
  const ro = new ResizeObserver(() => { if (!el.isConnected) return ro.disconnect(); if (!drag) place(); });
  ro.observe(el);
  window.padReload = () => el.isConnected ? reload() : (window.padReload = null);
  draw();
  load();
}

function remindChoices(nowDate = new Date()) {
  const at = (d, h, m = 0) => { const t = new Date(nowDate); t.setDate(t.getDate() + d); t.setHours(h, m, 0, 0); return t; };
  const out = [["In 15 minutes", new Date(+nowDate + 15 * 60e3)], ["In 1 hour", new Date(+nowDate + 60 * 60e3)]];
  if (nowDate.getHours() < 17) out.push(["This evening, 6 PM", at(0, 18)]);
  out.push(["Tomorrow, 9 AM", at(1, 9)]);
  const toMon = (8 - nowDate.getDay()) % 7 || 7;
  out.push(["Next Monday, 9 AM", at(toMon, 9)]);
  return out;
}

function localInput(d) {
  const p = n => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

function remindMenu(current, x, y, pick) {
  closeCtx();
  const choices = remindChoices();
  const m = document.createElement("div");
  m.className = "menu ctx-menu remind-menu";
  m.setAttribute("role", "menu");
  m.innerHTML = `<div class="menu-label">Remind me</div>
    ${choices.map(([label], i) => `<button type="button" role="menuitem" data-i="${i}">${svg(ICON.bell, 15)}${label}</button>`).join("")}
    <form class="remind-custom"><input type="datetime-local" aria-label="Pick a date and time" value="${localInput(current ? new Date(current) : new Date(Date.now() + 3600e3))}"><button type="submit" class="primary">Set</button></form>
    ${current ? `<div class="menu-sep"></div><button type="button" role="menuitem" class="danger-item" data-clear="1">${svg(ICON.x, 15)}Remove reminder</button>` : ""}`;
  placeMenu(m, x, y);
  const ipc = window.__TAURI_INTERNALS__;
  ipc?.invoke("notify_status").then(ok => {
    if (ok !== false || !m.isConnected) return;
    const warn = htmlEl(`<button type="button" class="notif-off">${svg(ICON.warn, 15)}<span>Mac notifications are off for Khinetic<b>Turn on</b></span></button>`);
    warn.onclick = () => { closeCtx(); ipc.invoke("notify_settings"); };
    $(".menu-label", m).after(warn);
  }, () => {});
  const done = at => { closeCtx(); pick(at); };
  m.addEventListener("click", e => {
    const b = e.target.closest("button[data-i], button[data-clear]");
    if (!b) return;
    done(b.dataset.clear ? "" : choices[+b.dataset.i][1].toISOString());
  });
  $(".remind-custom", m).onsubmit = e => {
    e.preventDefault();
    const d = new Date($("input", m).value);
    if (isNaN(d)) return;
    if (d <= new Date()) { toast("Pick a time in the future"); return; }
    done(d.toISOString());
  };
  m.addEventListener("keydown", e => { if (e.key === "Escape") { e.preventDefault(); closeCtx(); } });
  m.querySelector("button").focus();
}

function onReminder(x) {
  if ("Notification" in window && Notification.permission === "granted") {
    const note = new Notification("Reminder", { body: x.text, tag: `note-${x.id}`, data: { href: "#/" } });
    note.onclick = () => { window.focus(); location.hash = "#/"; note.close?.(); };
  }
  toast(`⏰ ${x.text}`, "ok", "#/");
  window.padReload?.();
}

async function homeView() {
  const main = $("#main");
  const today = new Date().toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
  main.innerHTML = `<div class="home-split"><div class="home-main">
    <header class="page-head hero home-head">
      <div><p class="kicker">${esc(today)}</p><h1>${greeting()}</h1><p class="sub" id="homeLine">&nbsp;</p><a class="home-week" id="homeWeek" aria-label="This week" title="See usage"></a></div>
      ${window.snow?.available() ? `<button type="button" class="icon snow-btn" id="snowBtn"></button>` : ""}
    </header>
    <div class="home-grid"><section class="home-needs" id="homeNeeds"></section><section class="home-card" id="homeNow" aria-live="polite"></section></div>
    <section class="home-sec" aria-labelledby="projHead"><h2 id="projHead">Projects <a class="home-sec-link" href="#/floor">Garden</a></h2><div class="proj-grid" id="homeProjects"></div></section>
    </div><div class="pad-resize" id="padResize" role="separator" aria-orientation="vertical" aria-label="Resize notes. Arrow keys change the width, double-click resets it." tabindex="0" title="Drag to resize. Double-click to reset."></div><aside class="pad" id="pad" aria-labelledby="padHead"></aside></div>`;
  padResizer($(".home-split"), $("#padResize"), $("#pad"));
  stickyPad($("#pad"));
  const snowBtn = $("#snowBtn");
  if (snowBtn) {
    const drawSnowBtn = () => {
      const on = window.snow.on(), label = on ? "Turn snow off" : "Turn snow on";
      snowBtn.innerHTML = svg(ICON.snow, 18, 1.8);
      snowBtn.setAttribute("aria-pressed", String(on));
      snowBtn.setAttribute("aria-label", label);
      snowBtn.title = on ? "Turn snow off. Brush a drift with the pointer, or drag it into a snowball." : label;
    };
    snowBtn.onclick = () => { window.snow.set(!window.snow.on()); drawSnowBtn(); };
    drawSnowBtn();
  }
  window.snow?.start();
  let needs = null, cardSig = "", lastNow = "", lastProj = "", week = null;
  const line = () => {
    const el = $("#homeLine");
    if (!el || !week) return;
    const n = needs ? needs.length : 0;
    const busy = (state.floor || []).reduce((t, r) => t + r.agents.filter(a => a.state === "working").length, 0);
    el.textContent = [busy ? `${busy} agent${busy > 1 ? "s are" : " is"} working.` : "Everyone is resting.", n ? `${n} thing${n > 1 ? "s" : ""} need${n > 1 ? "" : "s"} you.` : "Nothing needs you."].join(" ");
  };
  const drawNeeds = () => {
    const el = $("#homeNeeds");
    if (!el) return;
    el.innerHTML = homeNeedsHTML(needs);
    $$("[data-cid]", el).forEach(b => b.onclick = () => {
      const it = needs.find(x => x.c.id === +b.dataset.cid);
      const p = state.projects.find(x => x.id === +b.dataset.pid);
      if (p && it) cardModal(p, it.c);
    });
    line();
  };
  const loadNeeds = async rooms => {
    const sets = await Promise.all(rooms.map(r => api("GET", `/api/projects/${r.id}/cards`).then(cs => cs.map(c => ({ r, c })), () => [])));
    needs = sets.flat().filter(({ c }) => c.column === "qa" || (c.kind === "bug" && c.column !== "done"))
      .sort((x, y) => (x.c.column === "qa" ? 0 : 1) - (y.c.column === "qa" ? 0 : 1) || y.c.id - x.c.id);
    drawNeeds();
  };
  api("GET", "/api/metrics?days=7").then(m => {
    week = m;
    const el = $("#homeWeek");
    if (!el) return;
    el.innerHTML = [[m.runs, m.runs === 1 ? "run" : "runs"], [m.done, m.done === 1 ? "card done" : "cards done"], [tokens(m.input_tokens + m.output_tokens), "tokens"]]
      .map(([v, k]) => `<span class="week-stat"><b>${v}</b>${k}</span>`).join("");
    el.insertAdjacentHTML("afterbegin", `<span class="week-note">This week</span>`);
    el.href = "#/metrics";
    line();
  }, () => {});
  const draw = async () => {
    let rooms;
    try { rooms = await api("GET", "/api/floor"); } catch (err) { if (!lastNow && $("#homeNow")) { errorState($("#homeNow"), err, route); lastNow = "error"; } return; }
    const now = $("#homeNow");
    if (!now) return;
    state.floor = rooms;
    if (rooms.map(r => r.id).join() !== state.projects.map(p => p.id).join()) state.projects = rooms.map(({ agents, chats, counts, ...p }) => p);
    drawProjectList();
    if (!rooms.length) {
      main.querySelector(".home-grid").innerHTML = `<div class="empty"><div class="empty-icon">${svg(ICON.sprout, 26)}</div><h3>Nothing here yet</h3><p>Create a project and its agents will show up here.</p><button type="button" class="primary" id="firstProject">New project</button></div>`;
      $("#firstProject").onclick = newProject;
      return;
    }
    const nowSig = JSON.stringify(rooms.map(r => [...r.agents, ...r.chats].map(a => [a.session_id, a.state, a.activity, a.title])));
    if (nowSig !== lastNow) { lastNow = nowSig; now.innerHTML = homeNowHTML(rooms); line(); }
    else rooms.forEach(r => r.agents.forEach(a => { const t = now.querySelector(`[data-sid="${a.session_id}"] .home-time`); if (t) t.textContent = dur(a.seconds); }));
    const projSig = JSON.stringify(rooms.map(r => [r.id, r.name, r.emoji, r.counts, r.agents.filter(a => a.state === "working").length]));
    if (projSig !== lastProj) { lastProj = projSig; $("#homeProjects").innerHTML = rooms.map(homeProjectHTML).join(""); }
    const cs = JSON.stringify(rooms.map(r => r.counts));
    if (cs !== cardSig) { cardSig = cs; loadNeeds(rooms); }
  };
  drawNeeds();
  await draw();
  pollFloor(draw, () => $("#homeNow"));
}

function pollFloor(draw, mounted) {
  clearInterval(state.floorTimer);
  state.floorDraw = null;
  if (!mounted()) return;
  state.floorDraw = () => mounted() ? draw() : stopFloor();
  state.floorTimer = setInterval(() => { if (!document.hidden) state.floorDraw?.(); }, 3000);
}

function stopFloor() {
  clearInterval(state.floorTimer);
  state.floorDraw = null;
}

document.addEventListener("visibilitychange", () => { if (!document.hidden) state.floorDraw?.(); });

async function floorView(filter = "") {
  if (!FLOOR_FILTERS[filter]) filter = "";
  if (!filter) return homeView();
  const main = $("#main");
  const today = new Date().toLocaleDateString(undefined, { weekday: "long", day: "numeric", month: "long" });
  main.innerHTML = `<header class="page-head hero">
      <div><p class="kicker">${esc(today)}</p><h1>Garden</h1></div>
    </header>
    <section class="stats" aria-label="Filter the floor" id="stats"></section>
    ${filter ? `<div class="filter-bar"><span>Showing <b>${FLOOR_FILTERS[filter].label.toLowerCase()}</b></span><a href="#/floor">Show everything</a></div>` : ""}
    <section class="${filter && filter !== "working" ? "flists" : "rooms"}" aria-label="Projects" id="floor"></section>`;
  let last = "", lastStats = "";
  const draw = async () => {
    let rooms;
    const el = $("#floor");
    try { rooms = await api("GET", "/api/floor"); } catch (err) { if (el && !last) { errorState(el, err, route); last = "error"; } return; }
    if (!el) return;
    state.floor = rooms;
    if (rooms.map(r => r.id).join() !== state.projects.map(p => p.id).join()) state.projects = rooms.map(({ agents, chats, counts, ...p }) => p);
    drawProjectList();
    const sum = k => rooms.reduce((n, r) => n + (r.counts[k] || 0), 0);
    const working = rooms.reduce((n, r) => n + r.agents.filter(a => a.state === "working").length, 0);
    const vals = { working, qa: sum("qa"), bugs: sum("bugs"), done: sum("done") };
    const statSig = JSON.stringify(vals);
    if (statSig !== lastStats) {
      lastStats = statSig;
      $("#stats").innerHTML = Object.entries(FLOOR_FILTERS).map(([k, f]) => `<a class="stat ${filter === k ? "on" : ""}" href="${filter === k ? "#/floor" : "#/floor/" + k}" aria-pressed="${filter === k}" title="${filter === k ? "Show everything" : "Show only " + f.label.toLowerCase()}">
        <p>${f.label}</p><b class="${k === "bugs" && vals.bugs ? "bad" : ""}">${vals[k]}</b>${svg(ICON.filter, 15)}</a>`).join("");
    }
    const sig = JSON.stringify(rooms.map(r => [r.id, r.name, r.counts, r.agents.map(a => [a.session_id, a.state, a.activity, a.title])]));
    if (sig === last) {
      rooms.forEach(r => r.agents.forEach(a => {
        const t = el.querySelector(`.desk[data-sid="${a.session_id}"] .when`);
        if (t) t.textContent = a.state === "working" ? dur(a.seconds) : "idle · " + ago(a.updated_at);
      }));
      return;
    }
    last = sig;
    if (!rooms.length) {
      el.innerHTML = `<div class="empty"><div class="empty-icon">${svg(ICON.floor, 26)}</div><h3>The floor is empty</h3><p>Create a project and its agents will show up here.</p><button type="button" class="primary" id="firstProject">New project</button></div>`;
      $("#firstProject").onclick = newProject;
      return;
    }
    if (filter && filter !== "working") return drawCardList(el, rooms, FLOOR_FILTERS[filter]);
    const shown = filter === "working" ? rooms.filter(r => r.agents.some(a => a.state === "working")) : rooms;
    el.innerHTML = shown.map(r => roomHTML(r, filter === "working")).join("") || `<div class="empty small floor-empty"><p>${FLOOR_FILTERS.working.empty}</p></div>`;
  };
  await draw();
  pollFloor(draw, () => $("#floor"));
}

async function projectView(pid, tab, sid) {
  let p = state.projects.find(x => x.id === pid);
  if (!p) {
    await loadProjects().catch(() => {});
    p = state.projects.find(x => x.id === pid);
  }
  if (!p) { toast("That project no longer exists"); location.hash = "#/floor"; return; }
  else api("GET", "/api/projects").then(list => {
    if (list.some(x => x.id === pid)) return;
    state.projects = list;
    drawProjectList();
    if (location.hash.startsWith(`#/p/${pid}/`)) { toast("That project no longer exists"); location.hash = "#/floor"; }
  }, () => {});
  sessionStorage.setItem("lastProject", pid);
  const tabs = PROJECT_TABS.map(k => [k, ...TAB_INFO[k]]);
  const main = $("#main");
  main.innerHTML = `<header class="page-head row">
      <h1>${esc(p.name)}</h1>
    </header><div class="proj-body"><div id="pane" class="pane pane-${tab}"></div>
    <nav class="rail" aria-label="Project views">${tabs.map(([k, l, icon]) => `<a href="#/p/${pid}/${k}" data-tab="${k}" class="${tab === k ? "on" : ""}" ${tab === k ? 'aria-current="page"' : ""} aria-label="${l}" aria-keyshortcuts="${KEY.aria}+${PROJECT_TABS.indexOf(k) + 1}">${svg(icon, 18, 1.8)}<span class="rail-tip" aria-hidden="true">${l}<kbd>${KEY.mod}${PROJECT_TABS.indexOf(k) + 1}</kbd></span></a>`).join("")}</nav></div>`;
  const pane = $("#pane");
  if (tab === "overview") return overviewView(p, pane);
  if (tab === "chat") return chatView(p, pane, sid);
  if (tab === "board") return boardView(p, pane, sid);
  if (tab === "artifacts") return artifactsView(p, pane, sid);
  if (tab === "schedules") return schedulesView(p, pane);
  if (tab === "skills") return skillsView(sid, projectScope(p), pane);
  if (tab === "memory") return memoryView(p, pane, sessionStorage.getItem("memQ") || "").finally(() => sessionStorage.removeItem("memQ"));
  if (tab === "settings") return settingsView(p, pane);
}

async function overviewView(p, pane) {
  pane.innerHTML = `<div class="ov" id="ov" aria-busy="true"></div>`;
  let cards = [], sessions = [], arts = [], scheds = [], acts = [], usage = null, sig = "";
  const load = async () => {
    [cards, sessions, arts, scheds, acts, usage] = await Promise.all([
      api("GET", `/api/projects/${p.id}/cards`),
      api("GET", `/api/projects/${p.id}/sessions`),
      api("GET", `/api/projects/${p.id}/artifacts`).catch(() => []),
      api("GET", `/api/projects/${p.id}/schedules`).catch(() => []),
      api("GET", `/api/projects/${p.id}/activity?limit=12`).catch(() => []),
      api("GET", `/api/projects/${p.id}/usage`).catch(() => null),
    ]);
  };
  const draw = () => {
    const el = $("#ov", pane);
    if (!el || !pane.isConnected) return;
    el.removeAttribute("aria-busy");
    const room = (state.floor || []).find(r => r.id === p.id) || { agents: [] };
    const working = room.agents.filter(a => a.state === "working");
    const live = new Set(working.map(a => a.session_id));
    const count = k => cards.filter(c => c.column === k).length;
    const c = Object.fromEntries(PROJ_STAGES.map(([k]) => [k, count(k)]));
    const total = cards.length, bugs = cards.filter(x => x.kind === "bug" && x.column !== "done").length;
    const pct = total ? Math.round(c.done * 100 / total) : 0;
    const needs = cards.filter(x => x.column === "qa" || (x.kind === "bug" && x.column !== "done"))
      .sort((x, y) => (x.column === "qa" ? 0 : 1) - (y.column === "qa" ? 0 : 1) || y.id - x.id).map(x => ({ r: p, c: x }));
    sessions.forEach(s => { if (s.parent_id && live.has(s.id)) live.add(s.parent_id); });
    const chats = sessions.filter(s => !s.card_id || s.pinned).sort((a, b) => (live.has(b.id) - live.has(a.id)) || b.updated_at.localeCompare(a.updated_at)).slice(0, 6);
    const def = p.default_agent && state.meta.personas.some(x => x.key === p.default_agent) ? p.default_agent : "";
    const nextUp = scheds.filter(x => !x.paused && x.next_at).sort((a, b) => a.next_at.localeCompare(b.next_at))[0];
    el.innerHTML = `<section class="ov-head">
        <span class="ov-emoji${projDef(p)}" aria-hidden="true">${projIcon(p)}</span>
        <div class="ov-info">
          <p class="ov-status ${working.length ? "live" : ""}">${working.length ? `<i class="live-dot"></i>${working.length} agent${working.length > 1 ? "s" : ""} working` : "Resting"}</p>
          <dl class="ov-meta">
            <div><dt>Folder</dt><dd title="${esc(p.dir || "")}">${p.dir ? esc(p.dir) : "Private workspace"}</dd></div>
            <div><dt>Model</dt><dd>${esc(p.model || "Claude Code default")}</dd></div>
            <div><dt>New chats</dt><dd>${def ? esc(persona(def).name) : "Pick an agent"}</dd></div>
            <div><dt>Next scheduled</dt><dd>${nextUp ? `<a href="#/p/${p.id}/schedules">${esc(nextUp.title)}</a> · ${esc(whenText(nextUp.next_at))}` : `<a href="#/p/${p.id}/schedules">None yet</a>`}</dd></div>
          </dl>
        </div>
        <div class="ov-acts">
          <button type="button" class="primary" id="ovChat">${svg(ICON.chat, 15)}New chat</button>
          <button type="button" id="ovCard">${svg(ICON.plus, 15)}New card</button>
        </div>
      </section>
      <div class="ov-grid">
        <section class="ov-card ov-needs">${needs.length ? homeNeedsHTML(needs) : `<h2>Needs you</h2><p class="home-clear">${svg(ICON.check, 15)}Nothing in this project needs you.</p>`}</section>
        <section class="ov-card">
          <h2>Board <a class="home-sec-link" href="#/p/${p.id}/board">Open board</a></h2>
          <p class="ov-big"><b>${pct}%</b> done${total ? ` · ${total} card${total > 1 ? "s" : ""}` : ""}</p>
          <span class="proj-bar" role="img" aria-label="${PROJ_STAGES.map(([k, l]) => `${c[k]} ${l}`).join(", ")}">${PROJ_STAGES.filter(([k]) => c[k]).map(([k]) => `<i class="st-${k}" style="flex:${c[k]}"></i>`).join("")}</span>
          <span class="proj-legend">${PROJ_STAGES.map(([k, l]) => `<span class="${c[k] ? "" : "zero"}"><i class="st-${k}"></i><b>${c[k]}</b>${l}</span>`).join("")}</span>
          ${bugs ? `<span class="proj-bugs">${svg(ICON.warn, 13)}${bugs} open bug${bugs > 1 ? "s" : ""}</span>` : ""}
        </section>
        <section class="ov-card">
          <h2>Chats <a class="home-sec-link" href="#/p/${p.id}/chat">All chats</a></h2>
          <div class="ov-list">${chats.map(s => recentRow({ ...s, pname: p.name }, live, null, true, true)).join("") || `<p class="home-quiet">No chats yet.</p>`}</div>
        </section>
        <section class="ov-card">
          <h2>Artifacts <a class="home-sec-link" href="#/p/${p.id}/artifacts">All artifacts</a></h2>
          <div class="ov-list">${arts.slice(0, 6).map(x => `<a class="rc ov-art" href="#/p/${p.id}/artifacts/${x.id}"><span class="ov-art-ic" aria-hidden="true">${svg(ICON.doc, 16)}</span><span class="rc-txt"><span class="rc-t">${esc(x.title)}</span><span class="rc-p">${esc(x.kind)} · ${kb(x.size)}</span></span><time class="rc-when" datetime="${esc(x.updated_at)}" title="${esc(new Date(x.updated_at).toLocaleString())}">${ago(x.updated_at)}</time></a>`).join("") || `<p class="home-quiet">Nothing saved yet.</p>`}</div>
        </section>
        ${usage?.days ? spendHTML(usage) : ""}
        <section class="ov-card ov-feed">
          <h2>Activity</h2>
          ${acts.length ? `<ol class="feed">${acts.map(x => activityHTML(p, x)).join("")}</ol>` : `<p class="home-quiet">Nothing has happened yet.</p>`}
        </section>
      </div>`;
    $("#ovChat", el).onclick = e => def ? newChat(p.id, def) : newChatMenu(e.currentTarget, p.id);
    $("#ovCard", el).onclick = () => cardModal(p, { column: "todo", kind: "task", priority: "normal" });
    $$(".ov-needs [data-cid]", el).forEach(b => b.onclick = () => { const x = cards.find(y => y.id === +b.dataset.cid); if (x) cardModal(p, x); });
  };
  await load();
  draw();
  pollFloor(async () => {
    const rooms = await api("GET", "/api/floor").catch(() => null);
    if (!rooms || !$("#ov")) return;
    state.floor = rooms;
    const r = rooms.find(x => x.id === p.id);
    const next = JSON.stringify(r ? [r.counts, r.agents.map(a => [a.session_id, a.state, a.title])] : []);
    if (next === sig) {
      const fresh = await api("GET", `/api/projects/${p.id}/activity?limit=12`).catch(() => null);
      if (fresh && JSON.stringify(fresh) !== JSON.stringify(acts)) { acts = fresh; await load().catch(() => {}); draw(); }
      return;
    }
    const first = !sig;
    sig = next;
    if (first) return;
    await load().catch(() => {});
    draw();
  }, () => $("#ov"));
  state.floorDraw?.();
}

function spendHTML(u) {
  const days = u.days, money = v => `$${v.toFixed(2)}`;
  const tot = d => d.chat_tokens + d.sched_tokens;
  const top = Math.max(...days.map(tot), 1);
  const week = days.reduce((n, d) => n + tot(d), 0);
  const sched = days.reduce((n, d) => n + d.sched_tokens, 0);
  const usd = days.reduce((n, d) => n + d.chat_usd + d.sched_usd, 0);
  const label = d => new Date(d.day + "T12:00:00").toLocaleDateString([], { weekday: "short" });
  const bars = days.map((d, i) => {
    const t = tot(d), cost = d.chat_usd + d.sched_usd;
    const tip = `${new Date(d.day + "T12:00:00").toLocaleDateString([], { weekday: "long", month: "short", day: "numeric" })}: ${tokens(t)} tokens${d.sched_tokens ? `, ${tokens(d.sched_tokens)} scheduled` : ""}${cost ? ` · about ${money(cost)}` : ""}`;
    return `<li class="${i === days.length - 1 ? "today" : ""}" title="${esc(tip)}" aria-label="${esc(tip)}">
      <span class="sp-val">${t ? tokens(t) : ""}</span>
      <span class="sp-bar"><i class="sp-sched" style="height:${(d.sched_tokens / top) * 100}%"></i><i class="sp-chat" style="height:${(d.chat_tokens / top) * 100}%"></i></span>
      <span class="sp-day">${i === days.length - 1 ? "Today" : esc(label(d))}</span></li>`;
  }).join("");
  return `<section class="ov-card ov-spend">
    <h2>Usage <span class="sp-total">${tokens(week)} tokens in 7 days${usd ? `<small> · about ${money(usd)}</small>` : ""}</span></h2>
    ${week ? `<ol class="spend">${bars}</ol>
    <span class="sp-legend"><span><i class="sp-chat"></i>Chats and cards</span><span><i class="sp-sched"></i>Scheduled${sched ? ` · ${tokens(sched)}` : ""}</span><a href="#/metrics">All usage</a></span>` : `<p class="home-quiet">No Claude usage in the last 7 days.</p>`}
  </section>`;
}

const RUN_DONE = { ok: ["finished", "ok"], error: ["hit an error in", "bad"], stopped: ["was stopped in", "warn"] };

function activityHTML(p, x) {
  const who = x.actor ? `<b>${esc(WHO(x.actor))}</b>` : "";
  const card = x.card_id ? `<a href="#/p/${p.id}/board/${x.card_id}">#${x.card_id} ${esc(x.card_title)}</a>` : "";
  const chat = x.session_id ? `<a href="#/p/${p.id}/chat/${x.session_id}">${esc(x.title || "a chat")}</a>` : esc(x.title || "a chat");
  const [from, to] = (x.detail || "").split(">");
  const col = k => esc(COLNAME[k] || k);
  let text, icon = "lines", tone = "";
  if (x.type === "card") {
    icon = EVENT_ICON[x.kind] || "lines";
    text = {
      created: () => `${who || "Someone"} created ${card}`,
      moved: () => `${who || "Someone"} moved ${card} to ${col(to)}`,
      edited: () => `${who || "Someone"} edited ${card}`,
      priority: () => `${who || "Someone"} set ${card} to ${esc(to)} priority`,
      waits: () => `${who || "Someone"} changed what ${card} waits for`,
      approved: () => `${who || "Someone"} approved ${card}`,
      sent_back: () => `${who || "Someone"} sent back ${card}`,
    }[x.kind]?.() || `${who} ${esc(x.kind)} ${card}`;
  } else if (x.type === "run") {
    const [verb, t] = RUN_DONE[x.kind] || ["ran", ""];
    icon = x.kind === "ok" ? "check" : "warn";
    tone = t;
    text = `${who} ${verb} ${x.card_id ? card : chat}${x.tokens ? ` <span class="feed-cost" title="About ${usd(x.cost_usd)}">${tokText(x.tokens)}</span>` : ""}`;
  } else {
    icon = "clock";
    tone = x.kind === "failed" ? "bad" : "warn";
    text = `Schedule <a href="#/p/${p.id}/schedules">${esc(x.title)}</a> ${x.kind === "failed" ? "failed" : `was ${x.kind === "missed" ? "missed" : "skipped"}`}${x.detail ? `: ${esc(x.detail)}` : ""}`;
  }
  return `<li class="feed-row ${tone}"><span class="feed-ic">${svg(ICON[icon] || ICON.lines, 13)}</span><span class="feed-txt">${text}</span><time class="rc-when" datetime="${esc(x.at)}" title="${esc(new Date(x.at).toLocaleString())}">${esc(ago(x.at))}</time></li>`;
}

const DAY_NAMES = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const REPEATS = [["once", "Once"], ["daily", "Every day"], ["weekdays", "Weekdays"], ["weekly", "Weekly"], ["hourly", "Every few hours"]];
const SCHED_STATUS = { running: ["Running now", "live"], ran: ["Ran", "ok"], failed: ["Failed", "bad"], skipped: ["Skipped", "warn"], missed: ["Missed", "warn"] };
const SCHED_EXAMPLES = [
  { title: "Morning board summary", agent: "lead", prompt: "Summarize what changed on the board since yesterday and list open bugs, newest first.", repeat: "weekdays", at: "09:00" },
  { title: "Weekly release notes", agent: "pm", prompt: "Draft release notes from the cards moved to Done in the last 7 days.", repeat: "weekly", days: [1], at: "10:00" },
  { title: "Nightly regression check", agent: "qa", prompt: "Run the regression checklist for the main flows and report any failure as a bug card.", repeat: "daily", at: "22:00" },
];

function clockLabel(hm) {
  const [h, m] = (hm || "0:0").split(":").map(Number);
  return new Date(2000, 0, 1, h, m).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}

function whenText(iso) {
  const d = new Date(iso), today = new Date();
  const days = Math.round((new Date(d.toDateString()) - new Date(today.toDateString())) / 864e5);
  const day = days === 0 ? "Today" : days === 1 ? "Tomorrow" : days === -1 ? "Yesterday" : d.toLocaleDateString([], { weekday: "short", month: "short", day: "numeric" });
  return `${day}, ${d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" })}`;
}

function untilText(iso) {
  const s = (new Date(iso) - Date.now()) / 1000;
  if (s < 60) return "in under a minute";
  if (s < 3600) return `in ${Math.round(s / 60)} min`;
  if (s < 86400) return `in ${Math.round(s / 3600)} h`;
  return `in ${Math.round(s / 86400)} days`;
}

function schedRule(x) {
  const at = clockLabel(x.at);
  if (x.repeat === "once") return x.start ? `Once, ${whenText(x.start)}` : "Once";
  if (x.repeat === "daily") return `Every day at ${at}`;
  if (x.repeat === "weekdays") return `Weekdays at ${at}`;
  if (x.repeat === "weekly") return `${(x.days || []).map(d => DAY_NAMES[d]).join(", ")} at ${at}`;
  return x.every === 1 ? `Every hour from ${at}` : `Every ${x.every} hours from ${at}`;
}

function nextLocal(f, from = new Date()) {
  if (f.repeat === "once") { const t = new Date(f.start); return isNaN(t) || t <= from ? null : t; }
  const [h, m] = (f.at || "").split(":").map(Number);
  if (isNaN(h) || isNaN(m)) return null;
  if (f.repeat === "hourly") {
    const step = (+f.every || 0) * 3600e3;
    if (!step) return null;
    let t = new Date(from.getFullYear(), from.getMonth(), from.getDate(), h, m);
    while (t > from) t = new Date(+t - step);
    while (t <= from) t = new Date(+t + step);
    return t;
  }
  for (let d = 0; d <= 8; d++) {
    const t = new Date(from.getFullYear(), from.getMonth(), from.getDate() + d, h, m);
    const wd = t.getDay();
    const ok = f.repeat === "daily" || (f.repeat === "weekdays" && wd > 0 && wd < 6) || (f.repeat === "weekly" && (f.days || []).includes(wd));
    if (t > from && ok) return t;
  }
  return null;
}

function schedBody(x) {
  return { title: x.title, agent: x.agent, prompt: x.prompt, repeat: x.repeat, at: x.at, days: x.days || [], every: x.every || 0, start: x.start || "", fresh: !!x.fresh, paused: !!x.paused, trial: !!x.trial, post_card: !!x.post_card };
}

async function scheduleForm(p, x = {}, opts = {}) {
  const isNew = !x.id;
  const tpls = ((await api("GET", `/api/templates?project=${p.id}`).catch(() => [])) || []).filter(t => t.kind === "prompt");
  const f = { repeat: "weekdays", at: "09:00", days: [new Date().getDay()], every: 3, fresh: false, agent: p.default_agent || "lead", ...x };
  const startVal = f.start ? localInput(new Date(f.start)) : localInput(new Date(Date.now() + 3600e3));
  modal(`<form class="form sched-form" id="schedForm"><h3>${isNew ? "New schedule" : "Edit schedule"}</h3>
    ${opts.session ? `<p class="muted">Runs in the chat “${esc(opts.chatTitle || "this chat")}”.</p>` : ""}
    <div class="row-name"><label class="grow">Name<input name="title" maxlength="80" placeholder="Morning board summary" value="${esc(f.title || "")}"></label>
      <label>Agent<select name="agent">${state.meta.personas.map(a => `<option value="${esc(a.key)}" ${a.key === f.agent ? "selected" : ""}>${esc(a.name)}</option>`).join("")}</select></label></div>
    <label>Prompt ${tpls.length ? `<select class="sched-tpl" aria-label="Start from a template"><option value="">Start from a template…</option>${tpls.map(t => `<option value="${t.id}">${esc(t.name)}</option>`).join("")}</select>` : ""}
      <textarea name="prompt" rows="4" maxlength="4000" required placeholder="What should the agent do each time?">${esc(f.prompt || "")}</textarea></label>
    <div class="sched-blanks" hidden></div>
    <div class="sched-tpl-save"><button type="button" class="link" id="schedSaveTpl">Save this prompt as a template</button></div>
    <fieldset class="sched-when"><legend>When</legend>
      <div class="seg-pick" role="radiogroup" aria-label="Repeat">${REPEATS.map(([k, l]) => `<label><input type="radio" name="repeat" value="${k}" ${f.repeat === k ? "checked" : ""}><span>${l}</span></label>`).join("")}</div>
      <div class="sched-row">
        <label data-show="once">Date and time<input type="datetime-local" name="start" value="${startVal}"></label>
        <label data-show="daily weekdays weekly hourly">${f.repeat === "hourly" ? "Starting at" : "Time"}<input type="time" name="at" value="${esc(f.at || "09:00")}"></label>
        <label data-show="hourly">Every<select name="every">${[1, 2, 3, 4, 6, 8, 12, 24].map(n => `<option value="${n}" ${+f.every === n ? "selected" : ""}>${n} hour${n > 1 ? "s" : ""}</option>`).join("")}</select></label>
      </div>
      <div class="day-pick" data-show="weekly" role="group" aria-label="Days">${[1, 2, 3, 4, 5, 6, 0].map(d => `<label><input type="checkbox" name="day" value="${d}" ${(f.days || []).includes(d) ? "checked" : ""}><span>${DAY_NAMES[d]}</span></label>`).join("")}</div>
      <p class="sched-next" id="schedNext" aria-live="polite"></p>
    </fieldset>
    ${opts.session ? "" : `<div class="sched-chat" role="radiogroup" aria-label="Each run">
      <label class="pick"><input type="radio" name="fresh" value="0" ${f.fresh ? "" : "checked"}><span><b>Same chat</b><small>Every run continues one chat, so the agent remembers earlier runs.</small></span></label>
      <label class="pick"><input type="radio" name="fresh" value="1" ${f.fresh ? "checked" : ""}><span><b>New chat each time</b><small>A fresh chat per run, dated in its title.</small></span></label></div>`}
    <label class="check sched-trial"><input type="checkbox" name="post_card" ${f.post_card ? "checked" : ""}><span><b>Post the result as a card</b><small>After each run, the agent's final reply becomes a card in To do, so it shows up on the board.</small></span></label>
    <label class="check sched-trial" data-show="daily weekdays weekly hourly"><input type="checkbox" name="trial" ${f.trial ? "checked" : ""}><span><b>Try once first</b><small>Run only the next time, in a new chat, then pause so you can check the result before it repeats.</small></span></label>
    <p class="muted small">Runs use this project's permissions and Claude tokens. You can pause a schedule any time.</p>
    <div class="actions"><span class="grow"></span><button type="button" data-close>Cancel</button><button type="submit" class="primary">${isNew ? "Create schedule" : "Save changes"}</button></div>
  </form>`, el => {
    const form = $("#schedForm", el);
    const read = () => {
      const d = Object.fromEntries(new FormData(form));
      return { ...d, days: [...form.querySelectorAll("[name=day]:checked")].map(b => +b.value), every: +d.every || 0, fresh: d.fresh === "1", trial: d.trial === "on", post_card: d.post_card === "on", start: d.start ? new Date(d.start).toISOString() : "" };
    };
    const sync = () => {
      const v = read();
      form.querySelectorAll("[data-show]").forEach(n => { n.hidden = !n.dataset.show.split(" ").includes(v.repeat); });
      const atLabel = form.querySelector("[name=at]").parentElement.firstChild;
      atLabel.textContent = v.repeat === "hourly" ? "Starting at" : "Time";
      const t = nextLocal(v);
      $("#schedNext", el).textContent = t ? `Next run: ${whenText(t.toISOString())} (${untilText(t.toISOString())})` : v.repeat === "weekly" ? "Pick at least one day." : "Pick a time in the future.";
    };
    form.addEventListener("input", sync);
    form.addEventListener("change", sync);
    sync();
    const tplSel = $(".sched-tpl", form);
    const blanks = $(".sched-blanks", form);
    if (tplSel) tplSel.onchange = () => {
      const t = tpls.find(y => y.id === +tplSel.value);
      tplSel.value = "";
      if (!t) return;
      form.prompt.value = t.body;
      if (!form.title.value) form.title.value = t.name;
      if (t.agent) form.agent.value = t.agent;
      blanks.hidden = !t.fields.length;
      blanks.innerHTML = t.fields.length ? `<p class="muted small">Fill in the blanks for “${esc(t.name)}”:</p>${tplFieldsHTML(t)}` : "";
      $$("[data-field]", blanks).forEach(i => i.removeAttribute("autofocus"));
      blanks.oninput = () => { form.prompt.value = fillTemplate(t.body, tplValues(blanks)); };
      form.prompt.oninput = () => { blanks.hidden = true; blanks.innerHTML = ""; form.prompt.oninput = null; };
      ($("[data-field]", blanks) || form.prompt).focus();
      sync();
    };
    $("#schedSaveTpl", form).onclick = async () => {
      const body = form.prompt.value.trim();
      if (!body) { form.prompt.focus(); return toast("Write a prompt first", "err"); }
      const name = (form.title.value.trim() || body.split("\n")[0]).slice(0, 80);
      const t = await attempt(() => api("POST", "/api/templates", { kind: "prompt", name, body, project_id: p.id }));
      if (t) { tpls.push(t); toast(`Saved “${t.name}” as a template`, "ok"); }
    };
    (isNew && !f.prompt ? form.prompt : form.title).focus();
    form.onsubmit = async e => {
      e.preventDefault();
      const v = read();
      const body = { ...schedBody({ ...f, ...v }), ...(isNew && opts.session ? { session_id: opts.session, fresh: false } : {}) };
      const saved = await attempt(() => api(isNew ? "POST" : "PUT", isNew ? `/api/projects/${p.id}/schedules` : `/api/schedules/${x.id}`, body));
      if (!saved) return;
      closeModal();
      toast(saved.next_at ? `Scheduled: ${saved.title} · ${whenText(saved.next_at)}` : `Saved ${saved.title}`, "ok", `#/p/${p.id}/schedules`);
      if (location.hash.startsWith(`#/p/${p.id}/schedules`)) route();
    };
  }, { cls: "wide" });
}

function schedCardHTML(p, x) {
  const st = x.last && SCHED_STATUS[x.last.status];
  const next = x.paused ? "Paused" : x.next_at ? `${x.trial ? "Trial run" : "Next"}: ${whenText(x.next_at)} <span class="muted">· ${untilText(x.next_at)}${x.trial ? " · then pauses for you to check" : ""}</span>` : "Finished";
  const last = x.last ? `<span class="sched-last ${st ? st[1] : ""}" ${x.last.error ? `title="${esc(x.last.error)}"` : ""}><i aria-hidden="true"></i>${st ? st[0] : esc(x.last.status)} ${ago(x.last.fired_at)}${x.last.session_id ? ` · <a href="#/p/${p.id}/chat/${x.last.session_id}">Open chat</a>` : ""}${x.last.card_id ? ` · <button type="button" class="link" data-run-card="${x.last.card_id}">Card #${x.last.card_id}</button>` : ""}</span>` : `<span class="sched-last">No runs yet</span>`;
  return `<article class="sched-card ${x.paused ? "paused" : ""} ${pc(x.agent)}" data-id="${x.id}">
    <div class="sched-top">${initials(x.agent, "sm")}
      <div class="sched-txt"><b>${esc(x.title)}</b><span>${esc(persona(x.agent).name)} · ${esc(schedRule(x))} · ${x.fresh ? "new chat each run" : "same chat"}${x.post_card ? " · posts a card" : ""}</span></div>
      <span class="switch" title="${x.paused ? "Resume" : "Pause"}"><input type="checkbox" role="switch" data-pause aria-label="${x.paused ? "Resume" : "Pause"} ${esc(x.title)}" ${x.paused ? "" : "checked"}><span class="slider"></span></span>
    </div>
    <p class="sched-prompt">${esc(x.prompt)}</p>
    <div class="sched-meta"><span class="sched-nextline">${next}</span>${last}${x.last?.error && x.last.status !== "ran" ? `<span class="sched-why">${esc((x.last.error.charAt(0).toUpperCase() + x.last.error.slice(1)).replace(/\.?$/, "."))}</span>` : ""}<span class="sched-cost" title="About ${usd(x.week_cost || 0)}">${x.week_runs} run${x.week_runs === 1 ? "" : "s"} this week · ${tokText(x.week_tokens)}</span></div>
    <div class="sched-acts"><button type="button" data-run ${x.last && x.last.status === "running" ? "disabled" : ""}>${svg(ICON.play, 14)}Run now</button><button type="button" data-edit>${svg(ICON.edit, 14)}Edit</button><button type="button" data-hist aria-expanded="false" aria-controls="schedHist${x.id}" ${x.last ? "" : "hidden"}>${svg(ICON.lines, 14)}History</button><button type="button" class="icon danger" data-del title="Delete schedule" aria-label="Delete ${esc(x.title)}">${svg(ICON.trash, 15)}</button></div>
    <div class="sched-hist" id="schedHist${x.id}" hidden></div>
  </article>`;
}

function schedRunsHTML(p, runs) {
  if (!runs.length) return `<p class="muted">No runs yet.</p>`;
  return `<ol class="sched-runs">${runs.map(r => {
    const st = SCHED_STATUS[r.status];
    const why = r.error && r.status !== "ran" ? `<span class="sched-run-why">${esc(r.error)}</span>` : "";
    return `<li class="sched-run"><span class="sched-last ${st ? st[1] : ""}"><i aria-hidden="true"></i>${st ? st[0] : esc(r.status)}</span>
      <time datetime="${esc(r.fired_at)}" title="${esc(new Date(r.fired_at).toLocaleString())}">${esc(whenText(r.fired_at))}</time>
      <span class="sched-run-cost" title="${r.cost_usd ? `About ${usd(r.cost_usd)}` : ""}">${r.tokens ? tokText(r.tokens) : r.cost_usd ? usd(r.cost_usd) : ""}</span>
      <span class="sched-run-links">${r.session_id ? `<a href="#/p/${p.id}/chat/${r.session_id}">Open chat</a>` : ""}${r.card_id ? `<button type="button" class="link" data-run-card="${r.card_id}">Card #${r.card_id}</button>` : ""}</span>${why}</li>`;
  }).join("")}</ol>`;
}

function bindRunCards(p, root) {
  $$("[data-run-card]", root).forEach(b => b.onclick = async () => {
    const cards = await attempt(() => api("GET", `/api/projects/${p.id}/cards`));
    const c = cards && cards.find(y => y.id === +b.dataset.runCard);
    if (c) cardModal(p, c); else if (cards) toast("That card was deleted", "err");
  });
}

function budgetLine(b) {
  const spent = tokText(b.spent_tokens);
  const set = `<button type="button" class="link" id="budgetSet">${b.monthly_tokens || b.monthly_usd ? "Change" : "Set a monthly limit"}</button>`;
  if (!b.monthly_tokens && !b.monthly_usd) return `<span title="About ${usd(b.spent_usd)}">Scheduled runs this month: <b>${spent}</b></span>${set}`;
  const [used, cap, capText] = b.monthly_tokens ? [b.spent_tokens, b.monthly_tokens, tokText(b.monthly_tokens)] : [b.spent_usd, b.monthly_usd, usd(b.monthly_usd)];
  const pct = Math.min(100, Math.round(used * 100 / cap));
  const tone = used >= cap ? "over" : pct >= 80 ? "near" : "";
  return `<span class="${tone}">Scheduled runs this month: <b>${b.monthly_tokens ? spent : usd(b.spent_usd)}</b> of ${capText}${tone === "over" ? " · limit reached, schedules are skipped until next month" : ""}</span>
    <span class="budget-bar ${tone}" role="img" aria-label="${pct}% of the monthly limit used"><i style="width:${pct}%"></i></span>
    ${set}`;
}

function budgetForm(p, b) {
  const millions = b.monthly_tokens ? +(b.monthly_tokens / 1e6).toFixed(2) : "";
  modal(`<form class="form" id="budgetForm">
    <h2>Monthly limit</h2>
    <p class="muted">When scheduled runs in ${esc(p.name)} have used this many tokens in a month, Khinetic skips them until the month ends. Chats and Run now are not limited. Leave empty for no limit.</p>
    <label>Limit in millions of tokens<input name="tok" type="number" min="0" max="100000" step="0.5" inputmode="decimal" placeholder="No limit" value="${millions}"></label>
    ${b.monthly_usd ? `<p class="muted small">This replaces your earlier limit of ${usd(b.monthly_usd)}.</p>` : ""}
    <p class="muted small">So far this month: ${tokText(b.spent_tokens)}.</p>
    <div class="actions"><span class="grow"></span><button type="button" data-close>Cancel</button><button type="submit" class="primary">Save</button></div>
  </form>`, m => {
    const f = $("#budgetForm", m);
    $("input", f).focus();
    f.onsubmit = async e => {
      e.preventDefault();
      const v = $("input", f).value.trim();
      const n = v ? Math.round(+v * 1e6) : 0;
      if (await attempt(() => api("PUT", `/api/projects/${p.id}/schedule-budget`, { monthly_tokens: n, monthly_usd: 0 }))) { closeModal(); toast(n ? `Limit set to ${tokText(n)} a month` : "Monthly limit removed", "ok"); route(); }
    };
  });
}

async function schedulesView(p, pane) {
  const [list, budget] = await Promise.all([
    api("GET", `/api/projects/${p.id}/schedules`),
    api("GET", `/api/projects/${p.id}/schedule-budget`).catch(() => null),
  ]);
  if (!pane.isConnected) return;
  pane.innerHTML = `<div class="sched">
    <header class="sched-head"><div><h2>Schedules</h2><p class="muted">Agents run these prompts on their own, in your Mac's time. Each run uses Claude tokens. Runs between 8 PM and 8 AM are summed up in one notification at 8 AM.</p>${budget && list.length ? `<p class="sched-budget">${budgetLine(budget)}</p>` : ""}</div>
      <button type="button" class="primary" id="schedNew">${svg(ICON.plus, 15)}New schedule</button></header>
    ${list.length ? `<div class="sched-list">${list.map(x => schedCardHTML(p, x)).join("")}</div>` : `<div class="sched-empty"><div class="empty-icon">${svg(ICON.clock, 26)}</div><h3>Nothing scheduled</h3><p>Pick an idea to start from, or make your own.</p>
      <div class="sched-ideas">${SCHED_EXAMPLES.map((e, i) => `<button type="button" data-idea="${i}" class="${pc(e.agent)}">${initials(e.agent, "sm")}<span><b>${esc(e.title)}</b><small>${esc(persona(e.agent).name)} · ${esc(schedRule(e))}</small></span></button>`).join("")}</div></div>`}
  </div>`;
  $("#schedNew", pane).onclick = () => scheduleForm(p);
  const bs = $("#budgetSet", pane);
  if (bs) bs.onclick = () => budgetForm(p, budget);
  $$("[data-idea]", pane).forEach(b => b.onclick = () => scheduleForm(p, { ...SCHED_EXAMPLES[+b.dataset.idea] }));
  bindRunCards(p, pane);
  $$(".sched-card", pane).forEach(card => {
    const x = list.find(y => y.id === +card.dataset.id);
    $("[data-edit]", card).onclick = () => scheduleForm(p, x);
    const hist = $(".sched-hist", card), hb = $("[data-hist]", card);
    const openHist = async () => {
      hb.setAttribute("aria-expanded", "true");
      hist.hidden = false;
      hist.innerHTML = `<p class="muted">Loading…</p>`;
      const runs = await api("GET", `/api/schedules/${x.id}/runs`).catch(() => null);
      if (!hist.isConnected) return;
      hist.innerHTML = runs ? schedRunsHTML(p, runs) : `<p class="muted">Could not load the history.</p>`;
      bindRunCards(p, hist);
    };
    hb.onclick = () => {
      const open = hb.getAttribute("aria-expanded") !== "true";
      state.schedOpen = state.schedOpen || new Set();
      if (open) { state.schedOpen.add(x.id); openHist(); }
      else { state.schedOpen.delete(x.id); hb.setAttribute("aria-expanded", "false"); hist.hidden = true; }
    };
    if (state.schedOpen?.has(x.id) && x.last) openHist();
    $("[data-run]", card).onclick = async e => {
      e.currentTarget.disabled = true;
      if (await attempt(() => api("POST", `/api/schedules/${x.id}/run`))) toast(`${persona(x.agent).name} started “${x.title}”`, "ok");
      setTimeout(() => location.hash.startsWith(`#/p/${p.id}/schedules`) && route(), 700);
    };
    $("[data-pause]", card).onchange = async e => {
      const paused = !e.target.checked;
      if (await attempt(() => api("PUT", `/api/schedules/${x.id}`, schedBody({ ...x, paused })))) route();
      else e.target.checked = !paused;
    };
    $("[data-del]", card).onclick = async () => {
      if (!(await askConfirm({ title: `Delete “${x.title}”?`, body: "Past runs stay in their chats.", ok: "Delete", danger: true }))) return;
      if (await attempt(() => api("DELETE", `/api/schedules/${x.id}`))) { toast("Schedule deleted", "ok"); route(); }
    };
  });
}

let hideTip = null;

function miniTips(box, { row, text, title, sub }) {
  let tip = null, from = null;
  const hide = () => {
    tip?.remove();
    tip = null;
    if (from) { from.title = from.dataset.tip || ""; from = null; }
  };
  const show = a => {
    hideTip?.();
    hideTip = hide;
    const txt = $(text, a);
    if (!txt || getComputedStyle(txt).display !== "none") return;
    from = a;
    a.dataset.tip = a.title;
    a.title = "";
    const icon = $(".initials, .mini-initial", a)?.cloneNode(true);
    tip = document.createElement("div");
    tip.className = "sess-tip" + (a.dataset.agent ? " " + pc(a.dataset.agent) : "");
    tip.setAttribute("role", "tooltip");
    tip.innerHTML = `<span class="rc-txt"><span class="rc-t">${esc($(title, a).textContent)}</span>${sub(a) ? `<span class="rc-p">${esc(sub(a))}</span>` : ""}</span>`;
    if (icon) { icon.classList.remove("lg", "sm"); icon.classList.add("xs"); tip.prepend(icon); }
    document.body.appendChild(tip);
    const r = a.getBoundingClientRect(), h = tip.offsetHeight;
    tip.style.left = r.right + 10 + "px";
    tip.style.top = Math.max(8, Math.min(innerHeight - h - 8, r.top + r.height / 2 - h / 2)) + "px";
  };
  box.addEventListener("mouseover", e => {
    const a = e.target.closest(row);
    if (a && box.contains(a)) { if (a !== from) show(a); } else if (from) hide();
  });
  box.addEventListener("mouseleave", hide);
  box.addEventListener("focusin", e => { const a = e.target.closest(row); if (a && box.contains(a)) show(a); });
  box.addEventListener("focusout", hide);
  box.addEventListener("click", hide);
  box.addEventListener("scroll", hide, { capture: true, passive: true });
}

addEventListener("hashchange", () => hideTip?.());

const chatTipSub = a => [agentName(a.dataset.agent), $(".meta, .rc-p", a)?.textContent || "", a.closest(".sess-group")?.getAttribute("aria-label") === "Pinned" || a.closest("#pinnedList") ? "pinned" : ""].filter(Boolean).join(" · ");

const mainChatOf = (chats, id) => {
  const s = chats.find(x => x.id === id);
  return s?.card_id && !s.pinned ? s.parent_id : s?.id;
};

const tasksOf = sid => (state.tasks?.sessions || []).filter(s => s.card_id && s.parent_id === sid);

function taskState(s) {
  const c = state.tasks?.cards.find(x => x.id === s.card_id);
  if (s.running) return ["working", "Working"];
  if (!c) return ["old", "Card deleted"];
  if (c.session_id !== s.id) return ["old", "Earlier run"];
  if (c.column === "done") return ["done", "Done"];
  if (s.last_status === "error") return ["needs", "Failed"];
  if (c.column === "qa") return ["needs", "To check"];
  if (c.column === "doing") return ["needs", s.last_status === "stopped" ? "Stopped" : "Needs you"];
  return ["old", CARD_COL[c.column] || c.column];
}

function taskRuns(sid) {
  const byCard = new Map();
  for (const s of tasksOf(sid)) byCard.set(s.card_id, [...(byCard.get(s.card_id) || []), s]);
  return [...byCard.values()].map(runs => {
    const top = runs.find(s => s.running) || runs[0];
    return { top, older: runs.filter(s => s !== top) };
  });
}

function taskCounts(sid) {
  const n = { working: 0, needs: 0, total: 0 };
  for (const { top } of taskRuns(sid)) { n.total++; const [k] = taskState(top); if (k in n) n[k]++; }
  return n;
}

const taskNote = n => n.working ? `${n.working} working` : n.needs ? `${n.needs} need${n.needs === 1 ? "s" : ""} you` : "";

function taskInner(s) {
  const [k, label] = taskState(s);
  return `<span class="task-t">${esc(s.title)}</span><small>${esc(persona(s.agent).name)}</small><i class="task-st ${k}">${esc(label)}</i>`;
}

function taskForCard(sid, card) {
  const all = (state.tasks?.sessions || []).filter(s => s.card_id === card);
  return taskRuns(sid).find(t => t.top.card_id === card)?.top || all[0];
}

const openRuns = new Set();

function taskMenuHTML(p, sid) {
  const href = s => `href="#/p/${p.id}/chat/${s.id}"`;
  return taskRuns(sid).map(({ top, older }) => {
    const row = `<a class="task-row" role="menuitem" ${href(top)}>${taskInner(top)}</a>`;
    if (!older.length) return row;
    const open = openRuns.has(top.card_id);
    return row + `<button type="button" class="task-more" role="menuitem" data-runs="${top.card_id}" aria-expanded="${open}">${open ? "Hide" : "Show"} ${older.length} other run${older.length === 1 ? "" : "s"}</button>` +
      (open ? older.map(s => `<a class="task-row old-run" role="menuitem" ${href(s)}><span class="task-t">${esc(persona(s.agent).name)} · ${ago(s.updated_at)}</span>${s.running ? `<i class="task-st working">Working</i>` : ""}</a>`).join("") : "");
  }).join("");
}

function fillTasks(p, sid) {
  const n = taskCounts(sid), dd = $("#tasksDD");
  if (dd) {
    dd.hidden = !n.total;
    const note = taskNote(n);
    setHTML($("summary", dd), `${svg(ICON.lines, 15)}<span>Tasks ${n.total}</span>${note ? `<i class="task-st ${n.working ? "working" : "needs"}">${note}</i>` : ""}`);
    const menu = $(".menu", dd);
    setHTML(menu, taskMenuHTML(p, sid));
    menu.onclick = e => {
      const card = +e.target.closest("[data-runs]")?.dataset.runs;
      if (!card) return;
      e.stopPropagation();
      if (!openRuns.delete(card)) openRuns.add(card);
      setHTML(menu, taskMenuHTML(p, sid));
      $(`[data-runs="${card}"]`, menu)?.focus();
    };
  }
  $$("#msgs .task-row[data-card]").forEach(a => {
    const s = taskForCard(sid, +a.dataset.card);
    if (!s) return;
    a.href = `#/p/${p.id}/chat/${s.id}`;
    setHTML(a, taskInner(s));
  });
  $$("#sessionList .sess").forEach(a => {
    const s = state.tasks.sessions.find(x => x.id === +a.dataset.sid), m = $(".meta", a);
    if (s && m) m.outerHTML = sessMeta(s);
  });
}

async function loadTasks(pid) {
  const [sessions, cards] = await Promise.all([api("GET", `/api/projects/${pid}/sessions`), api("GET", `/api/projects/${pid}/cards`)]);
  sessions.sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  return { pid, sessions, cards };
}

let tasksTimer;
function refreshTasks() {
  clearTimeout(tasksTimer);
  tasksTimer = setTimeout(async () => {
    const at = () => location.hash.match(/^#\/p\/(\d+)\/chat\/(\d+)/);
    const m = at();
    if (!m || !state.tasks || state.tasks.pid !== +m[1]) return;
    const t = await loadTasks(+m[1]).catch(() => null);
    if (!t || at()?.[0] !== m[0]) return;
    state.tasks = t;
    fillTasks({ id: t.pid }, +m[2]);
  }, 300);
}

function nameOldTasks(sid, list) {
  const free = tasksOf(sid).map(s => ({ card: s.card_id, at: Date.parse(s.created_at) }));
  for (const m of list) {
    if (m.role !== "tool" || m.content !== "task run") continue;
    const at = Date.parse(m.created_at);
    const i = free.findIndex(t => Math.abs(t.at - at) <= 3000);
    if (i >= 0) m.content = `task run · #${free.splice(i, 1)[0].card}`;
  }
}

function sessMeta(s) {
  if (s.running) return `<span class="meta live">working</span>`;
  const n = s.card_id ? null : taskCounts(s.id), note = n && taskNote(n);
  if (note) return `<span class="meta ${n.working ? "live" : "needs"}">${note} · ${ago(s.updated_at)}</span>`;
  return `<span class="meta">${s.card_id ? "task · " : ""}${ago(s.updated_at)}</span>`;
}

const STARTERS = {
  lead: ["Plan the next release and split it into cards", "What is blocking the board right now?", "Triage the open bugs and suggest who takes each"],
  pm: ["Write user stories for ", "Draft release notes from the Done cards", "Summarize what changed this week"],
  qa: ["Write test cases for ", "Run a smoke test on ", "List the riskiest areas to test next"],
  qapm: ["Write test cases for ", "Write a user story with acceptance criteria for ", "Review this requirement for gaps: ", "Write a bug report: ", "Draft my status update for this week"],
  dev: ["Fix this bug: ", "Add a small feature: ", "Explain how this part of the code works: ", "Add tests for "],
  helper: ["Summarize this project's board", "Explain ", "Draft a short update for the team about "],
};

const CARD_COL = { todo: "To do", doing: "Doing", qa: "QA", done: "Done" };

function dayGroup(iso) {
  const d = new Date(iso), today = new Date();
  today.setHours(0, 0, 0, 0);
  const diff = Math.round((today - new Date(d.getFullYear(), d.getMonth(), d.getDate())) / 864e5);
  return diff <= 0 ? "Today" : diff === 1 ? "Yesterday" : diff < 7 ? "This week" : "Earlier";
}

function clock(iso) {
  const d = new Date(iso);
  if (isNaN(d)) return "";
  const t = d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
  return d.toDateString() === new Date().toDateString() ? t : `${d.toLocaleDateString([], { month: "short", day: "numeric" })}, ${t}`;
}

function stamp(iso) {
  const d = new Date(iso);
  if (isNaN(d)) return "";
  const today = new Date(), y = new Date(today), tm = new Date(today);
  y.setDate(today.getDate() - 1);
  tm.setDate(today.getDate() + 1);
  const t = d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
  const day = d.toDateString() === today.toDateString() ? "Today"
    : d.toDateString() === y.toDateString() ? "Yesterday"
    : d.toDateString() === tm.toDateString() ? "Tomorrow"
    : d.toLocaleDateString([], { weekday: "short", month: "short", day: "numeric", ...(d.getFullYear() !== today.getFullYear() && { year: "numeric" }) });
  return `${day}, ${t}`;
}

function timeHTML(m) {
  return m.created_at ? `<time class="msg-time" datetime="${esc(m.created_at)}" title="${esc(new Date(m.created_at).toLocaleString())}">${esc(stamp(m.created_at))}</time>` : "";
}

function startersHTML(per) {
  const list = STARTERS[per.key] || STARTERS.helper;
  return `<div class="empty small chat-start"><div class="empty-icon">${svg(ICON[per.key] || ICON.helper, 24)}</div>
    <h3>Start with ${esc(per.name)}</h3><p>Pick a starter or write your own. Type <b>#</b> to link a card.</p>
    <div class="starters" id="starters">${list.map(s => `<button type="button" class="starter" data-say="${esc(s)}">${esc(s.endsWith(" ") ? s.trim() + "…" : s)}</button>`).join("")}</div></div>`;
}

function chatMarkdown(title, per, list) {
  const parts = list.filter(m => (m.role === "user" || m.role === "assistant") && m.content)
    .map(m => `**${m.role === "user" ? "You" : per.name}:**\n\n${m.content}`);
  return `# ${title}\n\n${parts.join("\n\n---\n\n")}\n`;
}

function cardSuggest(input, getCards, anchor) {
  let box = null, items = [], sel = 0;
  const close = () => { box?.remove(); box = null; };
  const token = () => {
    const before = input.value.slice(0, input.selectionStart);
    const m = before.match(/(^|\s)#(\w*)$/);
    return m ? { q: m[2].toLowerCase(), start: before.length - m[2].length - 1 } : null;
  };
  const pick = c => {
    const t = token();
    if (!t) { close(); return; }
    const end = input.selectionStart, ins = `#${c.id} `;
    input.value = input.value.slice(0, t.start) + ins + input.value.slice(end);
    const pos = t.start + ins.length;
    input.setSelectionRange(pos, pos);
    close();
    input.dispatchEvent(new Event("input"));
    input.focus();
  };
  const draw = () => {
    box.innerHTML = items.map((c, i) => `<button type="button" role="option" aria-selected="${i === sel}" class="${i === sel ? "on" : ""}" data-i="${i}"><b>#${c.id}</b><span>${esc(c.title)}</span><small>${esc(CARD_COL[c.column] || c.column)}</small></button>`).join("");
    $$("[data-i]", box).forEach(b => b.onmousedown = e => { e.preventDefault(); pick(items[+b.dataset.i]); });
  };
  const update = async () => {
    if (!token()) { close(); return; }
    const cards = await getCards();
    const t = token();
    if (!t) { close(); return; }
    items = cards.filter(c => String(c.id).startsWith(t.q) || c.title.toLowerCase().includes(t.q)).slice(0, 6);
    if (!items.length) { close(); return; }
    if (!box) {
      box = htmlEl(`<div class="card-suggest" role="listbox" aria-label="Link a card"></div>`);
      anchor.appendChild(box);
      sel = 0;
    }
    sel = Math.min(sel, items.length - 1);
    draw();
  };
  input.addEventListener("input", update);
  input.addEventListener("blur", () => setTimeout(close, 120));
  return {
    handle(e) {
      if (!box) return false;
      if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); sel = (sel + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length; draw(); return true; }
      if ((e.key === "Enter" && !e.shiftKey && !e.isComposing) || e.key === "Tab") { e.preventDefault(); pick(items[sel]); return true; }
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); return true; }
      return false;
    },
  };
}

function linkCards(root, cards, sel = ".msg .body, .note, .btw-a") {
  const byId = new Map(cards.map(c => [c.id, c]));
  if (!byId.size) return;
  const re = /(^|[\s(\[,;:])#(\d{1,9})\b/g;
  for (const scope of $$(sel, root)) {
    const walk = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT, {
      acceptNode: n => n.parentElement.closest("code, pre, a, button") ? NodeFilter.FILTER_REJECT : re.test(n.data) ? (re.lastIndex = 0, NodeFilter.FILTER_ACCEPT) : NodeFilter.FILTER_SKIP,
    });
    const nodes = [];
    while (walk.nextNode()) nodes.push(walk.currentNode);
    for (const node of nodes) {
      const frag = document.createDocumentFragment();
      let last = 0, hit = false;
      for (const m of node.data.matchAll(re)) {
        const c = byId.get(+m[2]);
        if (!c) continue;
        const at = m.index + m[1].length;
        frag.append(node.data.slice(last, at));
        const b = document.createElement("button");
        b.type = "button";
        b.className = "card-ref";
        b.dataset.card = c.id;
        b.title = `${c.title} · ${CARD_COL[c.column] || c.column}`;
        b.textContent = `#${c.id}`;
        frag.append(b);
        last = at + m[2].length + 1;
        hit = true;
      }
      if (!hit) continue;
      frag.append(node.data.slice(last));
      node.replaceWith(frag);
    }
  }
}

async function chatView(p, pane, sid) {
  const roles = { lead: "Plans and hands out work", pm: "Stories, notes, updates", qa: "Tests and bug reports", qapm: "Tests, stories and updates", dev: "Code changes and fixes", helper: "Anything else" };
  localStorage.removeItem("chatsMini");
  const listPref = localStorage.getItem("chatList");
  const mini = listPref === "mini";
  const def = p.default_agent && state.meta.personas.some(x => x.key === p.default_agent) ? p.default_agent : "";
  pane.classList.toggle("chats-mini", mini);
  pane.innerHTML = `<aside class="sessions" aria-label="Chats">
      <div class="sess-head">
        <b class="sess-label">Chats</b>
        <div class="split dd newchat ${def ? "has-def" : ""}">${def ? `<button type="button" class="${pc(def)}" data-agent="${def}" title="New chat with ${esc(persona(def).name)}" aria-label="New chat with ${esc(persona(def).name)}">${svg(ICON.plus, 15)}<span class="sess-label">New</span></button>` : ""}<details><summary title="${def ? "New chat with another agent" : "New chat"}" aria-label="${def ? "New chat with another agent" : "New chat"}">${def ? `<svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5 8l7 8 7-8z"/></svg>` : `${svg(ICON.plus, 15)}<span class="sess-label">New</span>`}</summary>
          <div class="menu" role="menu"><div class="menu-label">New chat with</div>
          ${state.meta.personas.map(x => `<button type="button" role="menuitem" class="${pc(x.key)}" data-agent="${x.key}">${initials(x.key)}<span class="mi"><b>${esc(x.name)}</b><small>${roles[x.key] || ""}</small></span></button>`).join("")}</div></details></div>
        <button type="button" class="icon sess-collapse" id="sessCollapse">${svg(ICON.panel, 15)}</button>
      </div>
      <label class="search-box sm">${svg(ICON.search, 14)}<span class="sr-only">Search chats</span><input id="sessSearch" type="search" placeholder="Search"></label>
      <div id="sessionList"></div>
    </aside>
    <section class="chat" id="chat" aria-label="Conversation"></section>`;
  $$(".newchat [data-agent]", pane).forEach(b => b.onclick = () => { $(".newchat details", pane).open = false; newChat(p.id, b.dataset.agent); });
  const setMini = on => {
    pane.classList.toggle("chats-mini", on);
    const b = $("#sessCollapse");
    b.setAttribute("aria-label", on ? "Expand chat list" : "Collapse chat list");
    b.title = on ? "Expand chat list" : "Collapse chat list";
    b.setAttribute("aria-expanded", String(!on));
  };
  setMini(mini);
  miniTips($(".sessions", pane), { row: ".sess", text: ".txt", title: ".t", sub: chatTipSub });
  $("#sessCollapse").onclick = () => {
    const on = !pane.classList.contains("chats-mini");
    localStorage.setItem("chatList", on ? "mini" : "open");
    setMini(on);
  };
  state.tasks = await loadTasks(p.id);
  const sessions = state.tasks.sessions;
  const current = mainChatOf(sessions, sid);
  const list = $("#sessionList");
  const row = s => `<a href="#/p/${p.id}/chat/${s.id}" class="sess ${s.id === sid || s.id === current ? "on" : ""} ${unseenChat(s.id) ? "unseen" : ""} ${pc(s.agent)}" data-agent="${esc(s.agent)}" ${chatData(s)} data-title="${esc(s.title.toLowerCase())}" title="${esc(s.title)}">
      ${chatIcon(s.id, s.agent, "", s.icon)}<span class="txt"><span class="t">${esc(s.title)}</span>${sessMeta(s)}<span class="snip" hidden></span></span>
      <button type="button" class="icon pin" data-pin="${s.id}" data-on="${s.pinned ? 1 : ""}" title="${s.pinned ? "Unpin chat" : "Pin chat"}" aria-label="${s.pinned ? "Unpin" : "Pin"} chat ${esc(s.title)}">${svg(ICON.pin, 14)}</button>
      <button type="button" class="icon del" data-del="${s.id}" title="Delete chat" aria-label="Delete chat ${esc(s.title)}">${svg(ICON.x, 14)}</button></a>`;
  const pinned = sessions.filter(s => s.pinned);
  const tasks = sessions.filter(s => !s.pinned && s.card_id);
  const groups = pinned.length ? [["Pinned", pinned]] : [];
  for (const s of sessions.filter(s => !s.pinned && !s.card_id)) {
    const g = dayGroup(s.updated_at), last = groups[groups.length - 1];
    if (last && last[0] === g) last[1].push(s); else groups.push([g, [s]]);
  }
  const tasksHTML = tasks.length ? `<div class="sess-group sess-tasks" role="group" aria-label="Tasks" hidden><div class="sess-day">Tasks</div>${tasks.map(row).join("")}</div>` : "";
  list.innerHTML = sessions.length > tasks.length ? groups.map(([g, ss]) => `<div class="sess-group" role="group" aria-label="${g}"><div class="sess-day">${g}</div>${ss.map(row).join("")}</div>`).join("") + tasksHTML
    : `<div class="empty small sess-empty"><p>No chats yet. Press <b>New</b> to start one.</p></div>${tasksHTML}`;
  let searchTimer, searchSeq = 0;
  $("#sessSearch").oninput = e => {
    const q = e.target.value.trim(), lq = q.toLowerCase();
    const show = hits => {
      $$(".sess", list).forEach(a => {
        const inTitle = a.dataset.title.includes(lq), hit = hits && hits.get(+a.dataset.sid);
        a.hidden = !!q && !inTitle && !hit;
        const sn = $(".snip", a);
        sn.hidden = !hit || inTitle;
        sn.textContent = hit && !inTitle ? hit : "";
      });
      $$(".sess-group", list).forEach(g => { g.hidden = (!q && g.classList.contains("sess-tasks")) || !$$(".sess", g).some(a => !a.hidden); });
    };
    clearTimeout(searchTimer);
    const my = ++searchSeq;
    show(null);
    if (q.length < 2) return;
    searchTimer = setTimeout(async () => {
      const r = await api("GET", `/api/search?q=${encodeURIComponent(q)}&project=${p.id}`).catch(() => null);
      if (r && my === searchSeq) show(new Map(r.chats.map(h => [h.id, h.snippet])));
    }, 250);
  };
  $$("[data-pin]", list).forEach(b => b.onclick = async e => {
    e.preventDefault();
    e.stopPropagation();
    if (await setPinned(+b.dataset.pin, !b.dataset.on)) route();
  });
  $$("[data-del]", list).forEach(b => b.onclick = async e => {
    e.preventDefault();
    e.stopPropagation();
    if (!(await deleteChat(+b.dataset.del, b.closest(".sess").querySelector(".t").textContent))) return;
    const target = `#/p/${p.id}/chat`;
    if (location.hash === target) route(); else location.hash = target;
  });
  if (!sid && sessions.length) {
    let keep = 0;
    try { keep = +localStorage.getItem(`lastChat:${p.id}`); } catch {}
    location.replace(`#/p/${p.id}/chat/${(sessions.find(s => s.id === keep) || sessions.find(s => !s.card_id) || sessions[0]).id}`);
    return;
  }
  if (!sid) {
    $("#chat").innerHTML = `<div class="empty"><div class="empty-icon">${svg(ICON.flower, 26)}</div><h3>Start a chat</h3><p>Ask the <b>Lead</b> to plan and hand out work, <b>PM</b> for stories and updates, <b>QA</b> for test cases and bugs, or <b>Helper</b> for anything else.</p></div>`;
    return;
  }
  const session = sessions.find(s => s.id === sid);
  if (!session) { location.hash = `#/p/${p.id}/chat`; return; }
  renderChat(p, session);
}

async function renderChat(p, session) {
  const per = persona(session.agent);
  const chat = $("#chat");
  const draftKey = `draft:${session.id}`;
  const old = $("#input");
  let draft = old && old.dataset.sid == session.id ? old.value : "";
  if (!draft) try { draft = localStorage.getItem(draftKey) || ""; } catch {}
  chat.className = "chat " + pc(session.agent);
  const parent = session.card_id && state.tasks.sessions.find(s => s.id === session.parent_id);
  const back = !session.card_id ? "" : parent ? `<a class="chat-back" href="#/p/${p.id}/chat/${parent.id}" title="Back to ${esc(parent.title)}">‹ <span>${esc(parent.title)}</span></a>`
    : `<a class="chat-back" href="#/p/${p.id}/board">‹ <span>Board</span></a>`;
  try { localStorage.setItem("lastChat", `#/p/${p.id}/chat/${session.id}`); localStorage.setItem(`lastChat:${p.id}`, session.id); } catch {}
  chat.innerHTML = `<div class="chat-head" ${chatData(session)}><button type="button" class="head-icon" data-act="icon" title="Change icon" aria-label="Change chat icon">${chatIcon(session.id, session.agent, "lg", session.icon)}</button>
      <div class="who">${back}<b class="title">${esc(session.title)}</b><span class="sub">${esc(per.name)} agent${p.chrome ? " · Chrome on" : ""}<span id="chatCost"></span></span></div>
      <div class="right">${session.card_id ? "" : `<div class="split dd" id="tasksDD" hidden><details><summary title="Tasks started from this chat"></summary><div class="menu tasks-menu" role="menu" aria-label="Tasks started from this chat"></div></details></div>`}<span id="pageSlot"></span><button type="button" data-act="artifacts" title="Artifacts" aria-label="Artifacts">${svg(ICON.doc, 15)}Artifacts</button><span class="pill live" id="livePill" hidden><span class="live-dot"></span>Working</span><button type="button" class="icon focus-btn" data-focus></button>
        <div class="split dd chat-more"><details><summary title="Chat options" aria-label="Chat options">${svg(ICON.dots, 18)}</summary>
          <div class="menu" role="menu">
            <button type="button" role="menuitem" data-act="rename">${svg(ICON.edit, 15)}Rename</button>
            <button type="button" role="menuitem" data-act="icon">${svg(ICON.sprout, 15)}Change icon</button>
            <button type="button" role="menuitem" data-act="pin">${svg(ICON.pin, 15)}${session.pinned ? "Unpin" : "Pin to top"}</button>
            <button type="button" role="menuitem" data-act="copy">${svg(ICON.copy, 15)}Copy as Markdown</button>
            <button type="button" role="menuitem" data-act="save">${svg(ICON.download, 15)}Save as Markdown file</button>
            ${session.card_id ? `<button type="button" role="menuitem" data-act="card">${svg(ICON.plusbox, 15)}Open card #${session.card_id}</button>` : ""}
            <button type="button" role="menuitem" class="danger-item" data-act="delete">${svg(ICON.x, 15)}Delete chat</button>
          </div></details></div></div></div>
    <div class="msgs" id="msgs"></div>
    <div class="jump-wrap"><button type="button" id="jumpBtn" class="jump" hidden>${svg(ICON.down, 14)}Latest</button></div>
    <div class="quick" id="quick" hidden></div>
    <div class="pending" id="pendingBox" hidden></div>
    <div class="tray" id="tray" hidden></div>
    <form class="composer" id="composer">
      <input type="file" id="fileInput" multiple hidden>
      <button type="button" class="attach" id="attachBtn" title="Attach files (or paste a screenshot)" aria-label="Attach files">${svg(ICON.clip, 18)}</button>
      <button type="button" class="attach" id="tplBtn" title="Use a chat prompt template" aria-label="Use a chat prompt template" aria-haspopup="menu">${svg(ICON.doc, 18)}</button>
      <button type="button" class="attach" id="schedBtn" title="Schedule this message" aria-label="Schedule this message" aria-haspopup="dialog">${svg(ICON.clock, 18)}</button>
      <label class="sr-only" for="input">Message ${esc(per.name)}</label>
      <textarea id="input" rows="1" data-sid="${session.id}" placeholder="Message ${esc(per.name)}…"></textarea>
      <button type="button" id="stopBtn" class="stop" hidden aria-label="Stop ${esc(per.name)}">Stop</button>
      <button type="submit" id="send" class="primary">Send</button>
    </form>
`;
  let cards = null;
  const loadCards = async () => {
    if (!cards) {
      const cs = await api("GET", `/api/projects/${p.id}/cards`).catch(() => []);
      cards = cs.sort((a, b) => (a.column === "done") - (b.column === "done") || b.id - a.id);
    }
    return cards;
  };
  const act = async a => {
    const more = $(".chat-more details", chat);
    if (more) more.open = false;
    if (a === "rename") {
      const t = await askText({ title: "Rename chat", label: "Title", value: $(".chat-head .title", chat).textContent });
      if (t && (await attempt(() => api("PATCH", `/api/sessions/${session.id}`, { title: t })))) route();
    } else if (a === "icon") {
      const r = $(".head-icon", chat).getBoundingClientRect();
      chatMenu($(".chat-head", chat), r.left, r.bottom + 6);
    } else if (a === "artifacts") {
      artDrawer(p, chat, { session: session.id });
    } else if (a === "pin") {
      if (await setPinned(session.id, !session.pinned)) route();
    } else if (a === "copy") {
      navigator.clipboard.writeText(chatMarkdown($(".chat-head .title", chat).textContent, per, data.messages)).then(() => toast("Copied as Markdown", "ok"), () => toast("Copy failed"));
    } else if (a === "save") {
      const link = document.createElement("a");
      link.href = `/api/sessions/${session.id}/markdown`;
      link.download = "";
      document.body.append(link);
      link.click();
      link.remove();
      if (NATIVE) toast("Saved to your Downloads folder", "ok");
    } else if (a === "card") {
      const c = (await loadCards()).find(x => x.id === session.card_id);
      if (c) cardModal(p, c); else toast("This card no longer exists.", "err");
    } else if (a === "delete") {
      if (!(await deleteChat(session.id, $(".chat-head .title", chat).textContent))) return;
      location.hash = `#/p/${p.id}/chat`;
    }
  };
  $$("[data-act]", chat).forEach(b => b.onclick = () => act(b.dataset.act));
  let focusOn = false;
  try { focusOn = localStorage.getItem(`focus:${session.id}`) === "1"; } catch {}
  setFocus(session.id, focusOn);
  $(".focus-btn", chat).onclick = () => setFocus(session.id, !document.body.classList.contains("focus"));
  const msgs = $("#msgs");
  const jump = $("#jumpBtn", chat);
  msgs.onscroll = () => { jump.hidden = msgs.scrollHeight - msgs.scrollTop - msgs.clientHeight < 240; };
  jump.onclick = () => msgs.scrollTo({ top: msgs.scrollHeight, behavior: "smooth" });
  const data = await api("GET", `/api/sessions/${session.id}/messages`);
  const lastUser = [...data.messages].reverse().find(m => m.role === "user");
  markSeen("sessions", session.id);
  if (data.usage && data.usage.runs) {
    const c = $("#chatCost", chat);
    c.textContent = ` · ${tokText(tokTotal(data.usage))}`;
    c.title = usageTitle(data.usage);
  }
  const page = lastPage(data.messages);
  if (page) $("#pageSlot", chat).innerHTML = pageLinkHTML(page);
  nameOldTasks(session.id, data.messages);
  msgs.innerHTML = renderMsgs(data.messages) || startersHTML(per);
  fillTasks(p, session.id);
  msgs.scrollTop = msgs.scrollHeight;
  bindProposals(msgs, p, session);
  loadCards().then(cs => linkCards(msgs, cs));
  msgs.addEventListener("click", async e => {
    const chip = e.target.closest(".chip.art");
    if (chip && !e.metaKey && !e.ctrlKey && !e.shiftKey) {
      e.preventDefault();
      artDrawer(p, chat, { title: chip.dataset.text.replace(/^artifact save · /, ""), session: session.id });
      return;
    }
    const ref = e.target.closest(".card-ref");
    if (!ref) return;
    const c = (await loadCards()).find(x => x.id === +ref.dataset.card);
    if (c) cardModal(p, c); else toast("This card no longer exists.", "err");
  });

  const input = $("#input"), send = $("#send"), stopBtn = $("#stopBtn");
  const saveDraft = () => { try { input.value.trim() ? localStorage.setItem(draftKey, input.value) : localStorage.removeItem(draftKey); } catch {} };
  const grow = () => { input.style.height = "auto"; input.style.height = Math.min(input.scrollHeight, 240) + "px"; saveDraft(); };
  input.value = draft;
  input.oninput = grow;
  if (draft) requestAnimationFrame(grow);
  const fillInput = text => { input.value = text; grow(); input.focus(); input.setSelectionRange(text.length, text.length); };
  const editLast = () => fillInput(lastUser.content);
  const suggest = cardSuggest(input, loadCards, $("#composer", chat));
  input.onkeydown = e => {
    if (suggest.handle(e)) return;
    if (e.key === "ArrowUp" && !input.value && lastUser?.content && !chat.classList.contains("busy")) { e.preventDefault(); editLast(); return; }
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); $("#composer").requestSubmit(); }
  };
  const starters = $("#starters", msgs);
  if (starters) {
    $$("[data-say]", starters).forEach(b => b.onclick = () => fillInput(b.dataset.say));
    api("GET", `/api/templates?project=${p.id}`).catch(() => []).then(all => {
      const ts = all.filter(t => t.kind === "prompt").slice(0, 3);
      if (!starters.isConnected || !ts.length) return;
      starters.insertAdjacentHTML("beforeend", ts.map(t => `<button type="button" class="starter tpl" data-tpl="${t.id}" title="Template">${svg(ICON.doc, 14)}<span>${esc(t.name)}</span></button>`).join(""));
      $$("[data-tpl]", starters).forEach(b => b.onclick = async () => {
        const t = ts.find(x => x.id === +b.dataset.tpl);
        const v = await askTemplate(t);
        if (v) fillInput(fillTemplate(t.body, v));
      });
    });
  }
  const decorate = () => {
    if (!lastUser || chat.classList.contains("busy")) return;
    const users = $$(".msg.user", msgs), u = users[users.length - 1];
    if (u && lastUser.content) {
      u.insertAdjacentHTML("beforeend", `<button type="button" class="icon edit" title="Edit and send again (↑)" aria-label="Edit and send again">${svg(ICON.edit, 14)}</button>`);
      $(".edit", u).onclick = editLast;
    }
    const tail = data.messages.slice(data.messages.lastIndexOf(lastUser) + 1);
    if (tail.some(m => m.role === "assistant") || !tail.some(m => m.role === "error" || m.role === "system")) return;
    const ends = $$(".msg.error, .msg.system", msgs), end = ends[ends.length - 1];
    if (!end) return;
    end.insertAdjacentHTML("beforeend", `<button type="button" class="retry">${svg(ICON.retry, 13)}Retry</button>`);
    $(".retry", end).onclick = () => { input.value = lastUser.content || "Try again."; $("#composer").requestSubmit(); };
  };
  const quick = $("#quick");
  const showQuick = () => {
    const last = data.messages.filter(m => !["tool", "note", "proposal", "role_note", "btw"].includes(m.role)).pop();
    const opts = last && last.role === "assistant" ? quickReplies(last.content) : [];
    quick.hidden = !opts.length || chat.classList.contains("busy");
    quick.innerHTML = opts.map(o => `<button type="button" data-say="${esc(o.say)}">${o.n ? `<b>${o.n}</b>` : ""}<span>${esc(o.label)}</span></button>`).join("");
    $$("[data-say]", quick).forEach(b => b.onclick = () => { input.value = b.dataset.say; $("#composer").requestSubmit(); });
  };
  const setBusy = busy => {
    chat.classList.toggle("busy", busy);
    msgs.setAttribute("aria-busy", busy);
    $("#livePill", chat).hidden = !busy;
    if (busy) quick.hidden = true;
    stopBtn.hidden = !busy;
    input.placeholder = busy ? `Add an instruction for ${per.name}…` : `Message ${per.name}…`;
    send.setAttribute("aria-label", busy ? `Send to ${per.name} while it works` : "Send message");
  };
  stopBtn.onclick = () => { stopBtn.disabled = true; attempt(() => api("POST", `/api/sessions/${session.id}/stop`)).finally(() => { stopBtn.disabled = false; }); };
  const drawPending = (pending = [], queued = []) => {
    const box = $("#pendingBox", chat);
    box.hidden = !pending.length && !queued.length;
    box.innerHTML = pending.map(t => `<div class="pend"><span class="pend-tag">At next step</span><span class="pend-t">${esc(t)}</span></div>`).join("")
      + queued.map(q => `<div class="pend"><span class="pend-tag">Next turn</span><span class="pend-t">${esc(q.text || "Attached files")}</span><button type="button" class="icon pend-x" data-unq="${q.id}" title="Don't send" aria-label="Don't send this message">×</button></div>`).join("");
    $$("[data-unq]", box).forEach(b => b.onclick = async () => {
      if (await attempt(() => api("DELETE", `/api/sessions/${session.id}/queued/${b.dataset.unq}`))) refreshPending();
    });
  };
  const refreshPending = async () => {
    const d = await api("GET", `/api/sessions/${session.id}/messages`).catch(() => null);
    if (d && $("#chat") === chat) drawPending(d.pending, d.queued);
    return d;
  };
  drawPending(data.pending, data.queued);
  clearInterval(chat._watch);
  const watch = () => {
    let shown = data.messages.length;
    clearInterval(chat._watch);
    const t = chat._watch = setInterval(async () => {
      if ($("#chat") !== chat || streaming || !location.hash.endsWith(`/chat/${session.id}`)) return clearInterval(t);
      if (document.hidden) return;
      const d = await refreshPending();
      if (!d) return;
      if (d.messages.length !== shown) {
        shown = d.messages.length;
        const stick = msgs.scrollHeight - msgs.scrollTop - msgs.clientHeight < 80;
        nameOldTasks(session.id, d.messages);
        msgs.innerHTML = renderMsgs(d.messages);
        fillTasks(p, session.id);
        bindProposals(msgs, p, session);
        cards = null;
        loadCards().then(cs => linkCards(msgs, cs));
        if (stick) msgs.scrollTop = msgs.scrollHeight;
      }
      if (!d.running && !d.queued.length) { clearInterval(t); renderChat(p, (await refreshSession(p, session.id)) || session); }
    }, 1500);
  };
  let streaming = false;
  if (data.running || data.queued?.length) { setBusy(true); watch(); } else { showQuick(); decorate(); }
  const tray = attachTray(chat, session);
  const askBtw = async q => {
    if (!q) { toast("Type a question after /btw"); return; }
    input.value = ""; grow();
    $(".empty", msgs)?.remove();
    const card = htmlEl(btwHTML({ q }));
    const live = $(".msg.assistant.typing, .msg.assistant.streaming", msgs);
    live ? msgs.insertBefore(card, live) : msgs.appendChild(card);
    msgs.scrollTop = msgs.scrollHeight;
    try {
      const r = await api("POST", `/api/sessions/${session.id}/btw`, { text: q });
      card.outerHTML = btwHTML(r);
    } catch (err) {
      $(".btw-a", card).innerHTML = `<span class="err">${esc(err.message)}</span>`;
    }
  };
  $("#composer").onsubmit = async e => {
    e.preventDefault();
    const text = input.value.trim();
    if (/^\/btw(\s|$)/i.test(text)) return askBtw(text.replace(/^\/btw\s*/i, ""));
    if (tray.uploading()) { toast("Wait for the files to finish uploading"); return; }
    const files = tray.ready();
    if (!text && !files.length) return;
    if (chat.classList.contains("busy")) {
      input.value = ""; grow();
      const box = $("#pendingBox", chat);
      const chip = htmlEl(`<div class="pend checking"><span class="pend-tag">Checking</span><span class="pend-t">${esc(text || "Attached files")}</span></div>`);
      box.hidden = false;
      box.appendChild(chip);
      const r = await attempt(() => api("POST", `/api/sessions/${session.id}/inject`, { text, attachments: files.map(f => f.id), auto: true }));
      chip.remove();
      if (!r) { if (!input.value) { input.value = text; grow(); } await refreshPending(); return; }
      tray.clear();
      if (r.status === "answered") {
        const card = htmlEl(btwHTML(r.btw));
        const live = $(".msg.assistant.typing, .msg.assistant.streaming", msgs);
        live ? msgs.insertBefore(card, live) : msgs.appendChild(card);
        msgs.scrollTop = msgs.scrollHeight;
      }
      await refreshPending();
      if (r.status === "queued" && !streaming) watch();
      return;
    }
    input.value = ""; grow();
    tray.clear();
    $(".empty", msgs)?.remove();
    msgs.insertAdjacentHTML("beforeend", msgHTML({ role: "user", content: text, attachments: files, created_at: new Date().toISOString() }));
    const newBubble = () => {
      const b = document.createElement("div");
      b.className = "msg assistant typing";
      b.innerHTML = `<div class="body"></div>`;
      msgs.appendChild(b);
      return b;
    };
    let bubble = newBubble();
    msgs.scrollTop = msgs.scrollHeight;
    setBusy(true);
    streaming = true;
    clearInterval(chat._watch);
    let acc = "", raf = 0, paintTo = null;
    const flush = () => {
      if (!raf) return;
      cancelAnimationFrame(raf);
      raf = 0;
      paintTo.innerHTML = md(acc);
    };
    try {
      await stream(`/api/sessions/${session.id}/messages`, { text, attachments: files.map(f => f.id) }, (ev, d) => {
        const stick = msgs.scrollHeight - msgs.scrollTop - msgs.clientHeight < 80;
        const body = $(".body", bubble);
        if (ev !== "chunk") flush();
        if (ev === "chunk") {
          acc += d.text;
          bubble.classList.remove("typing");
          bubble.classList.add("streaming");
          paintTo = body;
          if (!raf) raf = requestAnimationFrame(() => {
            raf = 0;
            const keep = msgs.scrollHeight - msgs.scrollTop - msgs.clientHeight < 80;
            paintTo.innerHTML = md(acc);
            if (keep) msgs.scrollTop = msgs.scrollHeight;
          });
        }
        else if (ev === "note") { liveSteps(msgs, bubble).insertAdjacentHTML("beforeend", `<div class="note">${md(d.text)}</div>`); acc = ""; body.innerHTML = ""; bubble.classList.add("typing"); bubble.classList.remove("streaming"); }
        else if (ev === "tool_done") { toolDone(liveSteps(msgs, bubble), d); const u = d.meta?.url && safeURL(d.meta.url); if (u) $("#pageSlot", chat).innerHTML = pageLinkHTML(u); }
        else if (ev === "tool") { addTool(liveSteps(msgs, bubble), d); if (/^task run/.test(d.text)) refreshTasks(); const u = pageURL(d.text); if (u) $("#pageSlot", chat).innerHTML = pageLinkHTML(u); }
        else if (ev === "user") { msgs.insertBefore(htmlEl(msgHTML({ role: "user", content: d.text, attachments: d.attachments, created_at: new Date().toISOString() })), bubble); refreshPending(); }
        else if (ev === "turn") { bubble.classList.remove("typing", "streaming"); if (!acc) bubble.remove(); acc = ""; bubble = newBubble(); }
        else if (ev === "system") msgs.insertBefore(htmlEl(msgHTML({ role: "system", content: d.text })), bubble);
        else if (ev === "title") $(".chat-head .title", chat).textContent = d.title;
        else if (ev === "error") msgs.insertAdjacentHTML("beforeend", d.message === "stopped" ? msgHTML({ role: "system", content: "Stopped." }) : msgHTML({ role: "error", content: d.message }));
        if (stick) msgs.scrollTop = msgs.scrollHeight;
      });
      flush();
    } catch (err) {
      msgs.insertAdjacentHTML("beforeend", msgHTML({ role: "error", content: err.message }));
    }
    streaming = false;
    setBusy(false);
    if ($("#chat") !== chat) return;
    const fresh = await refreshSession(p, session.id);
    if ($("#chat") === chat) renderChat(p, fresh || session);
  };
  if (matchMedia("(min-width: 901px)").matches && !document.activeElement?.closest("#chatFly, #modal")) input.focus();
}

function liveSteps(msgs, bubble) {
  const prev = bubble.previousElementSibling;
  if (prev && prev.classList.contains("steps")) return $(".steps-body", prev);
  const el = htmlEl(`<details class="steps" open><summary>Working…</summary><div class="steps-body"></div></details>`);
  msgs.insertBefore(el, bubble);
  return $(".steps-body", el);
}

function stripMd(t) {
  return t.replace(/\*\*|__|`/g, "").replace(/\[([^\]]+)\]\([^)]*\)/g, "$1").replace(/\s+/g, " ").trim();
}

function quickReplies(content) {
  const lines = content.trim().split("\n");
  let end = lines.length - 1;
  while (end >= 0 && !lines[end].trim()) end--;
  const tail = [];
  let i = end;
  while (i >= 0 && /^\s*\d+[.)]\s+\S/.test(lines[i])) { tail.unshift(lines[i]); i--; }
  if (tail.length >= 2 && tail.length <= 6) {
    const lead = lines.slice(Math.max(0, i - 2), i + 1).join(" ");
    if (/\?|pick|choose|which|option|want|prefer/i.test(lead)) {
      return tail.map(l => {
        const m = l.match(/^\s*(\d+)[.)]\s+(.*)$/);
        const label = stripMd(m[2]);
        return { n: m[1], label: label.length > 70 ? label.slice(0, 68) + "…" : label, say: `${m[1]}. ${label}` };
      });
    }
  }
  const last = stripMd(lines[end] || "");
  if (/\?$/.test(last) && /^(should|do|shall|can|want|ok|okay|would|is|are|ready)\b|\b(go ahead|start|create|proceed|continue)\b/i.test(last)) {
    return [{ label: "Yes, go ahead", say: "Yes, go ahead." }, { label: "No", say: "No." }];
  }
  return [];
}

function proposalHTML(m) {
  let p;
  try { p = JSON.parse(m.content); } catch { return ""; }
  const pid = location.hash.match(/^#\/p\/(\d+)/)?.[1];
  const open = p.cards.filter(c => !c.card_id).length;
  const chain = p.cards.some(c => c.after && c.after.length);
  const after = c => c.after && c.after.length ? `<small class="prop-after">${svg(ICON.wait, 12)}After ${c.after.map(n => p.cards[n - 1]?.card_id ? "#" + p.cards[n - 1].card_id : "card " + n).join(", ")}${c.agent ? `, then ${esc(persona(c.agent).name)} starts it` : ""}</small>` : "";
  return `<div class="proposal" data-mid="${m.id}">
    <div class="prop-head">${svg(ICON.plusbox, 16)}<b>Proposed cards</b>${p.note ? `<span>${esc(p.note)}</span>` : ""}</div>
    ${p.cards.map((c, i) => `<label class="prop-row ${c.card_id ? "made" : ""}">
      ${c.card_id ? `<span class="made-mark">${svg(ICON.check, 14)}</span>` : `<input type="checkbox" data-i="${i}" checked>`}
      <span class="prop-main"><span class="prop-title">${chain ? `<span class="prop-n">${i + 1}</span>` : ""}${esc(c.title)}</span>${c.body ? `<small>${esc(stripMd(c.body).slice(0, 140))}</small>` : ""}${after(c)}</span>
      <span class="tag kind-${c.kind}">${c.kind}</span>${c.priority !== "normal" ? `<span class="tag prio-${c.priority}">${c.priority}</span>` : ""}
      ${c.agent ? `<span class="initials sm ${pc(c.agent)}" title="${esc(persona(c.agent).name)}">${INITIALS[c.agent]}</span>` : ""}
      ${c.card_id ? `<a href="#/p/${pid}/board" class="made-link">#${c.card_id}</a>` : ""}
    </label>`).join("")}
    ${open ? `<div class="prop-acts"><button type="button" class="primary" data-create>Create ${open} card${open > 1 ? "s" : ""}</button><span class="muted small">${chain ? "Cards go to To do. Cards with an agent start by themselves once the cards they wait for are Done." : "Cards go to To do. Nothing starts until you press Run."}</span></div>` : `<div class="prop-acts done"><span>All created.</span><a href="#/p/${pid}/board">Open board</a></div>`}
  </div>`;
}

function roleNoteHTML(m) {
  let n;
  try { n = JSON.parse(m.content); } catch { return ""; }
  const name = esc(persona(n.agent).name);
  const where = n.scope === "all" ? "all projects" : "this project";
  const head = `<div class="prop-head">${svg(ICON.edit, 16)}<b>Suggested instruction for ${name}</b>${n.why ? `<span>${esc(n.why)}</span>` : ""}</div>`;
  if (n.status) return `<div class="proposal role-note" data-mid="${m.id}">${head}<div class="role-text">${esc(n.text)}</div>
    <div class="prop-acts ${n.status === "added" ? "done" : "muted"}">${n.status === "added" ? `<span>Added to ${name} for ${where}.</span><a href="#/agents/${esc(n.agent)}/${n.scope === "all" ? 0 : location.hash.match(/^#\/p\/(\d+)/)?.[1] || 0}">Edit instructions</a>` : "<span>Dismissed.</span>"}</div></div>`;
  return `<div class="proposal role-note" data-mid="${m.id}">${head}
    <label class="sr-only" for="rn${m.id}">Instruction</label><textarea id="rn${m.id}" class="role-text" rows="2">${esc(n.text)}</textarea>
    <div class="prop-acts"><button type="button" class="primary" data-rn="add">Add to ${name}</button>
      <select data-rn-scope aria-label="Where it applies"><option value="project" ${n.scope !== "all" ? "selected" : ""}>This project</option><option value="all" ${n.scope === "all" ? "selected" : ""}>All projects</option></select>
      <button type="button" data-rn="dismiss">Dismiss</button><span class="muted small">Applies from the next chat. You can change it on the Agents page.</span></div></div>`;
}

function bindProposals(msgs, p, session) {
  $$(".role-note [data-rn]", msgs).forEach(b => b.onclick = async () => {
    const box = b.closest(".role-note");
    $$("button", box).forEach(x => { x.disabled = true; });
    const body = { action: b.dataset.rn, text: $("textarea", box).value, scope: $("[data-rn-scope]", box).value };
    const r = await attempt(() => api("POST", `/api/sessions/${session.id}/role-notes/${box.dataset.mid}`, body));
    if (!r) { $$("button", box).forEach(x => { x.disabled = false; }); return; }
    if (r.note.status === "added") toast(`Added to ${persona(r.note.agent).name}`, "ok");
    box.outerHTML = roleNoteHTML({ id: box.dataset.mid, content: JSON.stringify(r.note) });
  });
  $$(".proposal", msgs).forEach(box => {
    const btn = $("[data-create]", box);
    if (!btn) return;
    const sync = () => { const n = $$("input[data-i]:checked", box).length; btn.disabled = !n; btn.textContent = n ? `Create ${n} card${n > 1 ? "s" : ""}` : "Pick a card"; };
    box.onchange = sync;
    btn.onclick = async () => {
      const pick = $$("input[data-i]:checked", box).map(x => +x.dataset.i);
      btn.disabled = true;
      const r = await attempt(() => api("POST", `/api/sessions/${session.id}/proposals/${box.dataset.mid}`, { pick }));
      if (!r) { btn.disabled = false; return; }
      toast(`Created ${r.created.length} card${r.created.length > 1 ? "s" : ""}`, "ok");
      box.outerHTML = proposalHTML({ id: box.dataset.mid, content: JSON.stringify(r.proposal) });
      bindProposals(msgs, p, session);
    };
  });
}

async function refreshSession(p, sid) {
  loadRecent();
  const sessions = await api("GET", `/api/projects/${p.id}/sessions`).catch(() => []);
  const s = sessions.find(x => x.id === sid);
  const a = $(`#sessionList a[href$="/chat/${sid}"]`);
  if (s && a) {
    $(".t", a).textContent = s.title;
    a.dataset.title = s.title.toLowerCase();
    $(".meta", a).outerHTML = sessMeta(s);
  }
  return s;
}

const htmlEl = h => { const d = document.createElement("div"); d.innerHTML = h; return d.firstElementChild; };

function pageURL(text) {
  const m = text.match(/ · (https?:\/\/\S+)$/);
  if (!m) return null;
  try {
    const u = new URL(m[1]);
    return /^https?:$/.test(u.protocol) ? u : null;
  } catch { return null; }
}

const shortURL = u => (u.host.replace(/^www\./, "") + (u.pathname === "/" ? "" : u.pathname)).replace(/(.{48}).+/, "$1…");

function lastPage(list) {
  for (let i = list.length - 1; i >= 0; i--) {
    const u = list[i].role === "tool" && (list[i].meta?.url && safeURL(list[i].meta.url) || pageURL(list[i].content));
    if (u) return u;
  }
  return null;
}

function pageLinkHTML(u) {
  return `<a class="page-link" id="lastPage" href="${esc(u.href)}" target="_blank" rel="noopener noreferrer" title="Open ${esc(u.href)} in a new tab">${svg(ICON.globe, 14)}<span>${esc(shortURL(u))}</span>${svg(ICON.out, 13)}</a>`;
}

function chipHTML(text, n = 1) {
  const chrome = text.startsWith("in Chrome");
  const page = pageURL(text);
  if (page) {
    const label = text.slice(0, text.lastIndexOf(" · ")).replace(/^in Chrome: /, "");
    return `<a class="chip chrome page" href="${esc(page.href)}" target="_blank" rel="noopener noreferrer" title="Open ${esc(page.href)} in a new tab" data-text="${esc(text)}" data-n="${n}">${svg(ICON.globe, 13)}<span>${esc(label)} · <u>${esc(shortURL(page))}</u></span>${svg(ICON.out, 12)}${n > 1 ? `<i class="times">×${n}</i>` : ""}</a>`;
  }
  const task = text.match(/^task run · #(\d+)$/);
  if (task) return `<a class="chip task-row" data-card="${task[1]}" data-text="${esc(text)}" data-n="${n}"><span class="task-t">#${task[1]}</span><small>Starting…</small></a>`;
  const art = text.startsWith("artifact save");
  const icon = chrome ? ICON.globe : art ? ICON.doc : /^board/.test(text) ? ICON.plusbox : /^(remember|recall|forget)/.test(text) ? ICON.brain : /^skill/.test(text) ? ICON.puzzle : ICON.lines;
  const count = n > 1 ? `<i class="times">×${n}</i>` : "";
  const pid = location.hash.match(/^#\/p\/(\d+)/)?.[1];
  if (art && pid) return `<a class="chip art" href="#/p/${pid}/artifacts" title="${esc(text)}" data-text="${esc(text)}">${svg(icon, 13)}<span>${esc(text)}</span>${count}</a>`;
  return `<span class="chip ${chrome ? "chrome" : ""}" title="${esc(text)}" data-text="${esc(text)}" data-n="${n}">${svg(icon, 13)}<span>${esc(text)}</span>${count}</span>`;
}

function chipsHTML(list) {
  const runs = [];
  for (const t of list) {
    const last = runs[runs.length - 1];
    if (last && last[0] === t) last[1]++; else runs.push([t, 1]);
  }
  return runs.map(([t, n]) => chipHTML(t, n)).join("");
}

const ACT_WORDS = {
  click: ["click", "clicks", "Clicked"], typed: ["typed", "typed", "Typed"], key: ["key press", "key presses", "Pressed a key"],
  screenshot: ["screenshot", "screenshots", "Took a screenshot"], scroll: ["scroll", "scrolls", "Scrolled"], wait: ["wait", "waits", "Waited"],
  hover: ["hover", "hovers", "Hovered"], zoom: ["zoom", "zooms", "Zoomed in"], script: ["script", "scripts", "Ran a script"],
  read: ["page read", "page reads", "Read the page"], form: ["field filled", "fields filled", "Filled a field"],
  back: ["", "", "Went back"], forward: ["", "", "Went forward"], tab: ["tab action", "tab actions", ""],
  batch: ["action", "actions", ""], browser: ["browser action", "browser actions", ""],
  file: ["file read", "files read", ""], edit: ["file edit", "file edits", ""], command: ["command", "commands", ""],
  search: ["search", "searches", ""], todo: ["to-do update", "to-do updates", ""],
  find: ["look-up", "look-ups", ""],
};

const COMPUTER_ACT = { type: "typed", key: "key", screenshot: "screenshot", scroll: "scroll", scroll_to: "scroll", wait: "wait", hover: "hover", zoom: "zoom" };
const DEVTOOLS_ACT = { click: "click", "click at": "click", "type text": "typed", "press key": "key", "take screenshot": "screenshot", hover: "hover", "wait for": "wait", "evaluate script": "script", "take snapshot": "read", fill: "form", "fill form": "form", "list pages": "tab", "select page": "tab" };
const LOCAL_ACT = { Read: "file", Edit: "edit", Write: "edit", MultiEdit: "edit", NotebookEdit: "edit", Bash: "command", Grep: "search", Glob: "search", TodoWrite: "todo" };

function actOf(text) {
  const chrome = text.startsWith("in Chrome: ");
  const rest = chrome ? text.slice(11) : text;
  const cut = rest.indexOf(" · ");
  const name = cut < 0 ? rest : rest.slice(0, cut);
  const detail = cut < 0 ? "" : rest.slice(cut + 3);
  const count = (k, n = 1) => ({ t: "count", k, n, chrome, step: ACT_WORDS[k][2] || (chrome ? rest : text) });
  if (name === "navigate" || name === "navigate page" || name === "new page") {
    const url = pageURL(text);
    if (url) return { t: "page", url };
    if (detail === "back" || detail === "forward") return count(detail);
    return name === "navigate" ? { t: "keep" } : count("browser");
  }
  if (!chrome) return LOCAL_ACT[name] ? count(LOCAL_ACT[name]) : { t: "keep" };
  if (name === "computer") {
    if (/click|mouse/.test(detail)) return count("click");
    return count(COMPUTER_ACT[detail] || "browser");
  }
  if (DEVTOOLS_ACT[name]) return count(DEVTOOLS_ACT[name]);
  if (name === "find") return { t: "find", q: detail };
  if (name === "javascript tool") return count("script");
  if (name === "read page" || name === "get page text") return count("read");
  if (name === "form input") return count("form");
  if (name.startsWith("tabs")) return count("tab");
  if (name === "browser batch") {
    const n = +(detail.match(/^(\d+) actions/)?.[1] || 1);
    const url = pageURL(text);
    return url ? { t: "page", url, batch: n } : count("batch", n);
  }
  return count("browser");
}

const itemOf = x => typeof x === "string" ? { text: x } : x;

function dur(ms) {
  if (!(ms > 0)) return "";
  if (ms < 1000) return `${(ms / 1000).toFixed(1)}s`;
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s}s`;
  return `${Math.floor(s / 60)}m${s % 60 ? ` ${s % 60}s` : ""}`;
}

function stepLines(it, a) {
  const m = it.meta || {};
  const st = m.state || (it.live ? "run" : "");
  if (m.steps?.length) return m.steps.map((t, i) => ({ t, st: m.step_states?.[i] || (m.step_states ? "" : st) })).filter(x => x.t);
  const one = t => [{ t, st }];
  if (m.say && a.t !== "page") return one(m.say);
  if (a.t === "find") return one(`Looked for “${a.q}”`);
  if (a.t === "count") return a.k === "tab" ? [] : a.step ? one(a.step) : [];
  if (a.t === "page" && a.batch) return one(`Ran ${a.batch} actions`);
  return [];
}

const samePage = (a, b) => !!a && !!b && a.origin === b.origin && a.pathname.replace(/\/$/, "") === b.pathname.replace(/\/$/, "");

function segmentsOf(list, ctx) {
  const segs = [];
  let cur = null, last = ctx || null, moved = null;
  const follow = it => {
    const u = it.meta?.url && safeURL(it.meta.url);
    if (u && !samePage(u, cur?.url)) { moved = u; last = u; }
  };
  const start = (url, how, local) => { cur = { url, how, local, items: [], n: 1, head: null }; segs.push(cur); return cur; };
  for (const raw of list) {
    const it = itemOf(raw), a = actOf(it.text);
    if (a.t === "keep" && /^skill · claude-in-chrome$/.test(it.text)) continue;
    if (a.t === "keep") {
      const prev = segs[segs.length - 1];
      if (prev && prev.keep) prev.keep.push(it.text); else segs.push({ keep: [it.text] });
      cur = null;
      continue;
    }
    if (a.t === "page") {
      if (cur && cur.url && cur.how === "opened" && cur.url.href === a.url.href && !cur.items.length && !a.batch) { cur.n++; cur.head = it; continue; }
      start(a.url, "opened", false);
      last = a.url;
      moved = null;
      if (a.batch) cur.items.push({ it, a }); else cur.head = it;
      follow(it);
      continue;
    }
    const local = a.t === "count" && !a.chrome;
    if (!cur || cur.local !== local || (!local && moved)) { start(local ? null : last, local || !last ? "" : "on", local); moved = null; }
    cur.items.push({ it, a });
    if (!local) follow(it);
  }
  return { segs, last };
}

function shotsOf(it) {
  return (it.shots || []).filter(x => /^image\//.test(x.mime || ""));
}

function shotHTML(x, cap) {
  return `<button type="button" class="shot" data-shot="${x.id}" data-cap="${esc(cap)}" title="Open screenshot"><img src="/api/attachments/${x.id}" alt="" loading="lazy"></button>`;
}

function siteBadge(u) {
  const host = u.host.replace(/^www\./, "");
  let h = 0;
  for (const ch of host) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return `<span class="site" style="--h:${h % 360}" aria-hidden="true">${esc(host[0].toUpperCase())}</span>`;
}

function stepText(line) {
  const m = line.match(/^Opened (https?:\/\/\S+)$/);
  const u = m && safeURL(m[1]);
  if (!u) return esc(line);
  return `Opened <a href="${esc(u.href)}" target="_blank" rel="noopener noreferrer" title="${esc(u.href)}">${esc(shortURL(u))}${u.search ? `<small>${esc(u.search.length > 40 ? u.search.slice(0, 40) + "…" : u.search)}</small>` : ""}</a>`;
}

function segRowsHTML(seg) {
  const rows = [];
  const push = (line, it, lastLine, shots, ms, st) => {
    const m = it.meta || {};
    const prev = rows[rows.length - 1];
    const err = lastLine && (m.state === "err" || m.state === "warn") ? m.err : "";
    if (prev && prev.line === line && prev.st === st && !prev.shots.length && !shots.length && !err) {
      prev.n++;
      prev.ms += ms;
      return;
    }
    rows.push({ line, st, n: 1, ms, err, shots });
  };
  if (seg.head && seg.head.meta?.state === "err") push("Opened the page", seg.head, true, [], seg.head.meta.ms || 0, "err");
  for (const { it, a } of seg.items) {
    const lines = stepLines(it, a), shots = shotsOf(it);
    if (!lines.length) {
      if (it.meta?.state === "err" || shots.length) push(it.text.replace(/^in Chrome: /, ""), it, true, shots, it.meta?.ms || 0, it.meta?.state || "");
      continue;
    }
    const at = lines.map((l, i) => i).filter(i => /screenshot/i.test(lines[i].t) && lines[i].st !== "skip");
    const per = lines.map(() => []);
    const skip = at.length - shots.length;
    shots.forEach((x, k) => per[at.length ? at[Math.max(0, Math.min(at.length - 1, k + skip))] : lines.length - 1].push(x));
    lines.forEach((x, i) => push(x.t, it, i === lines.length - 1, per[i], lines.length === 1 ? it.meta?.ms || 0 : 0, x.st));
  }
  return rows.map(r => `<li class="st" data-st="${r.st || "none"}"><i class="st-i" aria-hidden="true"></i><span class="st-t">${stepText(r.line)}${r.n > 1 ? ` <i class="times">×${r.n}</i>` : ""}</span>${r.st === "skip" ? `<small>not run</small>` : ""}${r.ms ? `<small>${dur(r.ms)}</small>` : ""}${r.shots.map(x => `<button type="button" class="shot-ic" data-shot="${x.id}" data-cap="${esc(r.line)}" title="See screenshot" aria-label="See screenshot">${svg(ICON.camera, 13)}</button>`).join("")}${r.err ? `<em class="st-err">${esc(r.err)}</em>` : ""}</li>`).join("");
}

function segHTML(seg, i) {
  if (seg.keep) return `<div class="act-row"><div class="tools">${chipsHTML(seg.keep)}</div></div>`;
  if (!seg.head && seg.items.every(({ it, a }) => a.t === "count" && a.k === "tab" && it.meta?.state !== "err")) return "";
  const all = [seg.head, ...seg.items.map(x => x.it)].filter(Boolean);
  const totals = new Map();
  const add = (k, n) => totals.set(k, (totals.get(k) || 0) + n);
  for (const { it, a } of seg.items) {
    if (a.t === "find") add("find", 1);
    else if (a.t === "count") add(a.k, a.n);
    else if (a.t === "page" && a.batch) add("batch", it.meta?.steps?.length || a.batch);
  }
  const parts = [...totals].map(([k, n]) => k === "back" || k === "forward" ? `went ${k}${n > 1 ? ` ×${n}` : ""}` : `${n} ${ACT_WORDS[k][n === 1 ? 0 : 1]}`);
  const fails = all.filter(it => it.meta?.state === "err").length;
  const warns = all.filter(it => it.meta?.state === "warn").length;
  const running = all.some(it => it.live && !it.meta?.state);
  const ms = all.reduce((t, it) => t + (it.meta?.ms || 0), 0);
  const shots = all.flatMap(it => shotsOf(it).map(x => [x, it.meta?.say || "Screenshot"]));
  const lead = seg.url
    ? `${siteBadge(seg.url)}<a class="act-page" href="${esc(seg.url.href)}" target="_blank" rel="noopener noreferrer" title="Open ${esc(seg.url.href)} in a new tab"><span>${seg.how === "on" ? "On" : "Opened"} <u>${esc(shortURL(seg.url))}</u></span>${svg(ICON.out, 12)}${seg.n > 1 ? `<i class="times">×${seg.n}</i>` : ""}</a><button type="button" class="copy-url" data-copy-url="${esc(seg.url.href)}" title="Copy link" aria-label="Copy link">${svg(ICON.copy, 12)}</button>`
    : `<span class="pg-lead">${svg(seg.local ? ICON.lines : ICON.globe, 13)}<span>${seg.local ? "On this computer" : "In the browser"}</span></span>`;
  const facts = [parts.join(" · "), dur(ms), running ? "working…" : ""].filter(Boolean).join(" · ");
  const meta = `${facts ? `<span class="pg-facts">${esc(facts)}</span>` : ""}${fails ? `<span class="pg-fail">${svg(ICON.warn, 12)}${fails} failed</span>` : ""}${warns ? `<span class="pg-warn">${svg(ICON.warn, 12)}${plural(warns, "warning", "warnings")}</span>` : ""}`;
  const thumbs = shots.length ? `<span class="shots">${shots.slice(0, 3).map(([x, cap]) => shotHTML(x, cap)).join("")}${shots.length > 3 ? `<span class="shot-more">+${shots.length - 3}</span>` : ""}</span>` : "";
  const rows = segRowsHTML(seg);
  if (!rows) return `<div class="pg flat">${lead}${meta}${thumbs}</div>`;
  return `<details class="pg" data-seg="${i}"${fails || warns || running ? " open" : ""}><summary>${lead}${meta}${thumbs}</summary><ol class="pg-steps">${rows}</ol></details>`;
}

function actsHTML(list, ctx) {
  return segmentsOf(list, ctx).segs.map(segHTML).join("");
}

function runHTML(list, ctx) {
  return `<div class="acts-run" data-acts="${esc(JSON.stringify(list))}" data-ctx="${esc(ctx ? ctx.href : "")}">${actsHTML(list, ctx)}</div>`;
}

function redrawRun(run, list) {
  const ctx = run.dataset.ctx ? safeURL(run.dataset.ctx) : null;
  const open = new Map($$("details.pg", run).map(d => [d.dataset.seg, d.open]));
  run.dataset.acts = JSON.stringify(list);
  run.innerHTML = actsHTML(list, ctx);
  $$("details.pg", run).forEach(d => { if (open.has(d.dataset.seg)) d.open = open.get(d.dataset.seg); });
  const at = location.hash.match(/^#\/p\/(\d+)\/chat\/(\d+)/);
  if (at && state.tasks && list.some(x => /^task run/.test(x?.text))) fillTasks({ id: +at[1] }, +at[2]);
}

function runList(run) {
  try { return JSON.parse(run.dataset.acts || "[]"); } catch { return []; }
}

function addTool(box, d) {
  let run = box.lastElementChild?.classList.contains("acts-run") ? box.lastElementChild : null;
  if (!run) {
    const prev = [...box.querySelectorAll(".acts-run")].pop();
    const ctx = prev ? segmentsOf(runList(prev), prev.dataset.ctx ? safeURL(prev.dataset.ctx) : null).last : null;
    run = box.appendChild(htmlEl(runHTML([], ctx)));
  }
  const list = runList(run);
  list.push(typeof d === "string" ? { text: d } : { text: d.text, id: d.id, meta: d.meta, live: true });
  redrawRun(run, list);
}

function toolDone(box, d) {
  for (const run of box.querySelectorAll(".acts-run")) {
    const list = runList(run);
    const it = list.find(x => x && x.id === d.id);
    if (!it) continue;
    it.meta = d.meta;
    it.shots = d.shots || [];
    redrawRun(run, list);
    return;
  }
}

function safeURL(href) {
  try { return new URL(href); } catch { return null; }
}

function openShot(btn) {
  const box = btn.closest(".steps-body") || btn.closest(".acts-run") || document;
  const all = [...new Set($$("[data-shot]", box).map(b => b.dataset.shot))].map(id => ({ id, cap: $(`[data-shot="${id}"]`, box).dataset.cap }));
  let i = Math.max(0, all.findIndex(x => x.id === btn.dataset.shot));
  const draw = el => {
    const x = all[i];
    $(".shot-view", el).innerHTML = `<img src="/api/attachments/${x.id}" alt="${esc(x.cap)}"><figcaption><span>${esc(x.cap)}</span><small>${i + 1} of ${all.length}</small></figcaption>`;
    $("[data-prev]", el).disabled = i === 0;
    $("[data-next]", el).disabled = i === all.length - 1;
  };
  modal(`<figure class="shot-view"></figure><div class="actions"><button type="button" data-prev>Previous</button><button type="button" data-next>Next</button><span class="grow"></span><a class="btn" href="/api/attachments/${all[i].id}" target="_blank" rel="noopener" data-full>Open full size</a><button type="button" class="primary" data-close>Close</button></div>`, el => {
    const go = n => { i = Math.min(all.length - 1, Math.max(0, i + n)); draw(el); $("[data-full]", el).href = `/api/attachments/${all[i].id}`; };
    $("[data-prev]", el).onclick = () => go(-1);
    $("[data-next]", el).onclick = () => go(1);
    el.addEventListener("keydown", e => { if (e.key === "ArrowLeft") go(-1); if (e.key === "ArrowRight") go(1); });
    draw(el);
    $("[data-close]", el).focus();
  }, { cls: "wide shot-card" });
}

document.addEventListener("click", e => {
  const c = e.target.closest("[data-copy-url]");
  if (c) {
    e.preventDefault();
    navigator.clipboard.writeText(c.dataset.copyUrl).then(() => toast("Link copied", "ok"), () => toast("Couldn't copy the link"));
    return;
  }
  const b = e.target.closest("[data-shot]");
  if (!b) return;
  e.preventDefault();
  openShot(b);
});

function shortNote(text, max = 110) {
  if (text.length <= max) return text;
  const head = text.slice(0, max);
  const stop = head.search(/[.!?](?=\s)[^.!?]*$/);
  if (stop > 30) return head.slice(0, stop + 1);
  const space = head.lastIndexOf(" ");
  return (space > 30 ? head.slice(0, space) : head).replace(/[\s,;:·-]+$/, "") + "…";
}

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

function stepsHTML(group) {
  const notes = group.filter(m => m.role === "note");
  const tools = group.filter(m => m.role === "tool");
  const body = [];
  let pending = [], ctx = null;
  const flush = () => {
    if (!pending.length) return;
    body.push(runHTML(pending, ctx));
    ctx = segmentsOf(pending, ctx).last;
    pending = [];
  };
  for (const m of group) {
    if (m.role === "tool") { pending.push({ text: m.content, id: m.id, meta: m.meta, shots: m.attachments }); continue; }
    flush();
    body.push(`<div class="note">${md(m.content)}</div>`);
  }
  flush();
  if (!notes.length) return body.join("");
  const hosts = new Set();
  for (const m of tools) {
    const a = actOf(m.content);
    if (a.t === "page") hosts.add(a.url.host.replace(/^www\./, ""));
    const u = m.meta?.url && safeURL(m.meta.url);
    if (u) hosts.add(u.host.replace(/^www\./, ""));
  }
  const acts = tools.filter(m => !/^skill · claude-in-chrome$/.test(m.content) && actOf(m.content).k !== "tab").reduce((n, m) => n + (m.meta?.steps?.filter(Boolean).length || 1), 0);
  const fails = tools.filter(m => m.meta?.state === "err");
  const warns = tools.filter(m => m.meta?.state === "warn").length;
  const span = group.length > 1 ? Date.parse(group[group.length - 1].created_at) - Date.parse(group[0].created_at) + (group[group.length - 1].meta?.ms || 0) : 0;
  const head = [plural(acts, "action", "actions") + (hosts.size ? ` on ${plural(hosts.size, "site", "sites")}` : ""), dur(span)].filter(Boolean).join(" · ");
  const firstFail = fails[0] && (fails[0].meta.say || fails[0].meta.steps?.find(Boolean) || fails[0].content.replace(/^in Chrome: /, ""));
  const firstWarn = tools.find(m => m.meta?.state === "warn")?.meta.err;
  const outcome = firstFail ? `Failed at: ${firstFail}` : firstWarn ? firstWarn : shortNote(stripMd(notes[notes.length - 1].content));
  return `<details class="steps"><summary><span>${head}</span>${fails.length ? `<b class="pg-fail">${svg(ICON.warn, 12)}${fails.length} failed</b>` : ""}${warns ? `<b class="pg-warn">${svg(ICON.warn, 12)}${warns}</b>` : ""}<em${firstFail ? ' class="out-fail"' : firstWarn ? ' class="out-warn"' : ""}>${esc(outcome)}</em></summary><div class="steps-body">${body.join("")}</div></details>`;
}

function renderMsgs(list) {
  let out = "", group = [];
  const flush = () => { if (group.length) out += stepsHTML(group); group = []; };
  for (const m of list) {
    if (m.role === "tool" && /^(board|role) propose/.test(m.content)) continue;
    if (m.role === "tool" || m.role === "note") { group.push(m); continue; }
    flush();
    out += msgHTML(m);
  }
  flush();
  return out;
}

const MAX_UPLOAD = 10 << 20;

function attachTray(chat, session) {
  const tray = $("#tray", chat), fileInput = $("#fileInput", chat);
  const key = `att:${session.id}`;
  let items = [];
  try { items = JSON.parse(localStorage.getItem(key) || "[]").map(x => ({ ...x, state: "ok", preview: /^image\/(png|jpeg|gif|webp)$/.test(x.mime) ? `/api/attachments/${x.id}` : "" })); } catch {}
  const save = () => {
    const ok = items.filter(x => x.state === "ok").map(({ id, name, mime, size }) => ({ id, name, mime, size }));
    try { ok.length ? localStorage.setItem(key, JSON.stringify(ok)) : localStorage.removeItem(key); } catch {}
  };
  const draw = () => {
    save();
    tray.hidden = !items.length;
    tray.innerHTML = items.map((x, i) => `<span class="att-chip ${x.state}" title="${esc(x.err || x.name)}">
        ${x.preview ? `<img src="${x.preview}" alt="">` : svg(ICON.doc, 16)}
        <span class="att-name">${esc(x.name)}</span><span class="att-size">${x.state === "up" ? "uploading…" : x.state === "err" ? "failed" : kb(x.size)}</span>
        <button type="button" class="icon" data-rm="${i}" aria-label="Remove ${esc(x.name)}">${svg(ICON.x, 13)}</button></span>`).join("");
    $$("[data-rm]", tray).forEach(b => b.onclick = () => { const [x] = items.splice(+b.dataset.rm, 1); if (x.preview) URL.revokeObjectURL(x.preview); draw(); });
  };
  const add = list => {
    for (const f of list) {
      if (items.length >= 6) { toast("Attach at most 6 files to one message"); break; }
      if (f.size > MAX_UPLOAD) { toast(`${f.name} is larger than 10 MB`); continue; }
      if (!f.size) continue;
      const name = f.name && f.name !== "image.png" ? f.name : `screenshot-${new Date().toISOString().slice(0, 19).replace(/[T:]/g, "-")}.${(f.type.split("/")[1] || "png").replace("jpeg", "jpg")}`;
      const x = { name, size: f.size, state: "up", preview: /^image\/(png|jpeg|gif|webp)$/.test(f.type) ? URL.createObjectURL(f) : "" };
      items.push(x);
      fetch(`/api/sessions/${session.id}/attachments?name=${encodeURIComponent(name)}`, { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: f })
        .then(async r => { if (!r.ok) throw new Error((await r.text()).trim() || r.statusText); return r.json(); })
        .then(a => { Object.assign(x, a, { state: "ok" }); draw(); }, err => { x.state = "err"; x.err = err.message; toast(`${name}: ${err.message}`); draw(); });
    }
    draw();
  };
  draw();
  $("#attachBtn", chat).onclick = () => fileInput.click();
  $("#tplBtn", chat).onclick = e => promptTemplateMenu(session.project_id, $("#input", chat), e.currentTarget);
  $("#schedBtn", chat).onclick = () => scheduleForm(state.projects.find(x => x.id === session.project_id) || { id: session.project_id }, { agent: session.agent, prompt: $("#input", chat).value.trim() }, { session: session.id, chatTitle: session.title });
  fileInput.onchange = () => { add([...fileInput.files]); fileInput.value = ""; };
  $("#input", chat).addEventListener("paste", e => {
    const files = [...(e.clipboardData?.files || [])];
    if (files.length) { e.preventDefault(); add(files); }
  });
  const zone = $("#composer", chat);
  zone.ondragover = e => { if ([...e.dataTransfer.types].includes("Files")) { e.preventDefault(); zone.classList.add("drop"); } };
  zone.ondragleave = () => zone.classList.remove("drop");
  zone.ondrop = e => { if (!e.dataTransfer.files.length) return; e.preventDefault(); zone.classList.remove("drop"); add([...e.dataTransfer.files]); };
  return {
    uploading: () => items.some(x => x.state === "up"),
    ready: () => items.filter(x => x.state === "ok").map(x => ({ id: x.id, name: x.name, mime: x.mime, size: x.size, preview: x.preview })),
    clear: () => { items = []; draw(); },
  };
}

function attachmentsHTML(list) {
  if (!list || !list.length) return "";
  return `<div class="atts">${list.map(a => {
    const src = a.preview || `/api/attachments/${a.id}`;
    return /^image\/(png|jpeg|gif|webp)$/.test(a.mime)
      ? `<a class="att-img" href="/api/attachments/${a.id}" target="_blank" rel="noopener" title="${esc(a.name)}"><img src="${src}" alt="${esc(a.name)}" loading="lazy"></a>`
      : `<a class="att-file" href="/api/attachments/${a.id}" download="${esc(a.name)}" title="Download ${esc(a.name)}">${svg(ICON.doc, 15)}<span>${esc(a.name)}</span><small>${kb(a.size)}</small></a>`;
  }).join("")}</div>`;
}

function btwHTML(b) {
  return `<div class="btw"><div class="btw-q"><span class="btw-tag">Side question</span>${esc(b.q)}</div><div class="btw-a">${b.a ? md(b.a) : `<span class="muted">Thinking…</span>`}</div>${b.a ? `<div class="btw-foot">Answered without interrupting · not added to the agent's work${b.tokens ? ` · ${tokText(b.tokens)}` : ""}</div>` : ""}</div>`;
}

const openLong = new Set();

function userBody(m) {
  const html = esc(m.content).replace(/\n/g, "<br>");
  const long = m.content.length > 700 || m.content.split("\n").length > 14;
  if (!long) return `<div class="body">${html}</div>`;
  const open = openLong.has(m.id);
  return `<div class="body long ${open ? "open" : ""}">${html}</div><button type="button" class="fold-btn" data-fold="${m.id}" aria-expanded="${open}">${open ? "Show less" : "Show all"}</button>`;
}

function msgHTML(m) {
  if (m.role === "tool") return `<div class="tools">${chipHTML(m.content)}</div>`;
  if (m.role === "note") return `<div class="note">${md(m.content)}</div>`;
  if (m.role === "proposal") return proposalHTML(m);
  if (m.role === "role_note") return roleNoteHTML(m);
  if (m.role === "btw") { try { return btwHTML(JSON.parse(m.content)); } catch { return ""; } }
  if (m.role === "error") return `<div class="msg error" role="alert">${esc(m.content)}${timeHTML(m)}</div>`;
  if (m.role === "system") return `<div class="msg system">${esc(m.content)}</div>`;
  if (m.role === "user") return `<div class="msg user">${m.content ? userBody(m) : ""}${attachmentsHTML(m.attachments)}${timeHTML(m)}</div>`;
  const hasTable = window.mdTables(m.content).length > 0;
  return `<div class="msg assistant"><div class="body">${md(m.content)}</div><div class="msg-actions"><button type="button" class="icon copy" title="Copy" aria-label="Copy message" data-copy="${esc(m.content)}">${svg(ICON.copy, 15)}</button>${hasTable ? `<button type="button" class="copy-as" data-copy-as="tsv" data-src="${esc(m.content)}">Copy for Sheets</button>` : ""}<button type="button" class="copy-as" data-copy-as="jira" data-src="${esc(m.content)}">Copy for Jira</button><button type="button" class="copy-as" data-note="add" data-src="${esc(m.content)}" title="Add this reply, or its list items, to your notepad">${svg(ICON.edit, 13)}Add to notes</button><button type="button" class="copy-as" data-note="remind" data-src="${esc(m.content)}" title="Add to your notepad with a reminder">${svg(ICON.bell, 13)}Remind me</button></div>${timeHTML(m)}</div>`;
}

async function stream(url, body, on) {
  const r = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (!r.ok) throw new Error((await r.text()).trim());
  const reader = r.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += dec.decode(value, { stream: true });
    let i;
    while ((i = buf.indexOf("\n\n")) >= 0) {
      const block = buf.slice(0, i);
      buf = buf.slice(i + 2);
      let ev = "message", data = "";
      for (const line of block.split("\n")) {
        if (line.startsWith("event: ")) ev = line.slice(7);
        else if (line.startsWith("data: ")) data += line.slice(6);
      }
      if (data) on(ev, JSON.parse(data));
    }
  }
}

const COLNAME = { todo: "To do", doing: "Doing", qa: "QA", done: "Done" };

function waitHTML(c) {
  if (!c.waits_for || !c.waits_for.length || c.column === "done") return "";
  const ids = c.waits_for.map(id => "#" + id).join(", ");
  const then = c.run_agent && c.column === "todo" ? ` · then ${esc(persona(c.run_agent).name)} starts it` : "";
  return `<div class="card-wait${c.blocked ? "" : " ready"}">${svg(c.blocked ? ICON.wait : ICON.check, 13)}<span>${c.blocked ? "Waits for " + ids : "Ready, " + ids + " done"}${c.blocked ? then : ""}</span></div>`;
}

function cardHTML(p, c) {
  return `<div class="card${c.blocked && c.column === "todo" ? " is-blocked" : ""}${c.running ? " is-running " + pc(c.agent) : ""}" role="listitem" draggable="true" tabindex="0" data-id="${c.id}" aria-label="Card #${c.id}: ${esc(c.title)}, ${c.kind}, ${c.priority} priority${c.running ? ", agent running" : ""}. Press Enter to open.">
    <div class="card-top"><span class="tag kind-${c.kind}">${c.kind}</span>${c.priority !== "normal" ? `<span class="tag prio-${c.priority}">${c.priority}</span>` : ""}${c.origin === "schedule" ? `<span class="tag from-sched" title="Posted by a schedule">${svg(ICON.clock, 12)}Scheduled</span>` : ""}</div>
    <div class="card-title">${esc(c.title)}</div>
    ${c.body ? `<div class="card-body">${esc(c.body.slice(0, 240))}</div>` : ""}
    ${waitHTML(c)}
    <div class="card-foot"><span>#${c.id}</span><span class="grow"></span>${runBadge(p, c)}</div>
  </div>`;
}

async function boardView(p, pane, openId) {
  const cards = await api("GET", `/api/projects/${p.id}/cards`);
  if (!location.hash.startsWith(`#/p/${p.id}/board`)) return;
  if (openId) {
    history.replaceState(null, "", `#/p/${p.id}/board`);
    const c = cards.find(x => x.id === openId);
    if (c) setTimeout(() => cardModal(p, c));
    else toast("That card no longer exists");
  }
  const f = state.boardFilter;
  const hasSched = cards.some(c => c.origin === "schedule");
  const fl = !hasSched && (f === "sched" || f === "mine") ? "all" : f;
  const shown = cards.filter(c => fl === "all" || (fl === "bug" && c.kind === "bug") || (fl === "sched" && c.origin === "schedule") || (fl === "mine" && c.origin !== "schedule"));
  const chip = (k, l) => `<button type="button" data-filter="${k}" aria-pressed="${fl === k}">${l}</button>`;
  pane.innerHTML = `<div class="board-tools">
      <div class="seg" role="group" aria-label="Filter cards">${chip("all", "All kinds")}${chip("bug", "Bugs only")}${hasSched ? chip("sched", "From schedules") + chip("mine", "Hide scheduled") : ""}</div>
      <span class="grow"></span><button type="button" class="primary" id="newCard">New card</button>
    </div>
    <div class="board-wrap"><div class="board">${state.meta.columns.map(col => {
      const cs = shown.filter(c => c.column === col);
      return `<section class="col" data-col="${col}" aria-labelledby="col-${col}">
        <div class="col-head"><b id="col-${col}">${COLNAME[col] || col}</b><span class="count" aria-label="${cs.length} cards">${cs.length}</span>${col === "qa" && cs.length ? `<span class="needs">needs you</span>` : ""}<button type="button" data-add="${col}" title="Add card" aria-label="Add card to ${COLNAME[col] || col}">+</button></div>
        <div class="cards" role="list" aria-labelledby="col-${col}">${cs.map(c => cardHTML(p, c)).join("") || `<div class="empty-drop">${col === "done" ? "Drag finished cards here" : "Nothing here"}</div>`}</div>
      </section>`;
    }).join("")}</div></div>`;
  $$("[data-filter]", pane).forEach(b => b.onclick = () => { state.boardFilter = b.dataset.filter; boardView(p, pane); });
  $("#newCard").onclick = () => cardModal(p, { column: "todo", kind: state.boardFilter === "bug" ? "bug" : "task", priority: "normal" });
  $$("[data-add]", pane).forEach(b => b.onclick = () => cardModal(p, { column: b.dataset.add, kind: "task", priority: "normal" }));
  $$("[data-run]", pane).forEach(b => b.onclick = e => {
    e.stopPropagation();
    const c = cards.find(x => x.id == b.dataset.run);
    startRun(p, c, b.dataset.agent || c.run_agent || suggestAgent(c));
  });
  $$(".split details", pane).forEach(d => d.ontoggle = () => {
    if (d.open) $$(".split details[open]", pane).forEach(o => o !== d && (o.open = false));
  });
  $$(".card", pane).forEach(el => {
    el.onclick = e => { if (e.target.closest(".split, .running, a")) return; cardModal(p, cards.find(c => c.id == el.dataset.id)); };
    el.onkeydown = e => { if ((e.key === "Enter" || e.key === " ") && e.target === el) { e.preventDefault(); cardModal(p, cards.find(c => c.id == el.dataset.id)); } };
    el.ondragstart = e => { e.dataTransfer.setData("text/plain", el.dataset.id); el.classList.add("dragging"); };
    el.ondragend = () => el.classList.remove("dragging");
  });
  $$(".col", pane).forEach(col => {
    const zone = $(".cards", col);
    col.ondragover = e => {
      e.preventDefault();
      col.classList.add("over");
      const drag = $(".dragging", pane);
      if (!drag) return;
      $(".empty-drop", zone)?.remove();
      const after = [...zone.querySelectorAll(".card:not(.dragging)")].find(c => e.clientY < c.getBoundingClientRect().top + c.offsetHeight / 2);
      after ? zone.insertBefore(drag, after) : zone.appendChild(drag);
    };
    col.ondragleave = e => { if (!col.contains(e.relatedTarget)) col.classList.remove("over"); };
    col.ondrop = async e => {
      e.preventDefault();
      col.classList.remove("over");
      const id = e.dataTransfer.getData("text/plain");
      const position = [...zone.querySelectorAll(".card")].findIndex(c => c.dataset.id === id);
      try { await api("POST", `/api/cards/${id}/move`, { column: col.dataset.col, position }); } catch (err) { toast(err.message); }
      boardView(p, pane);
    };
  });
}

function suggestAgent(c) {
  return c.kind === "bug" || c.column === "qa" ? "qa" : c.kind === "story" ? "pm" : "helper";
}

function runBadge(p, c) {
  const thread = c.session_id ? `#/p/${p.id}/chat/${c.session_id}` : "";
  if (c.running) {
    const per = persona(c.agent);
    return `<a class="running ${pc(c.agent)}" href="${thread}"><span class="live-dot"></span>${esc(per.name)} working${p.chrome ? " · in Chrome" : ""}</a>`;
  }
  const open = thread ? `<a class="icon-link" href="${thread}" title="Open the agent's last thread" aria-label="Open the agent's last thread">${svg(ICON.chat, 15)}</a>` : "";
  if (c.column === "done") return open;
  const sug = c.run_agent || suggestAgent(c);
  const agents = state.meta.personas.filter(x => x.key !== "lead");
  return open + `<div class="split"><button type="button" data-run="${c.id}" title="Run with ${esc(persona(sug).name)}" aria-label="Run card #${c.id} with ${esc(persona(sug).name)}">${svg(ICON.play, 11, 0, "currentColor")}Run</button>
    <details><summary aria-label="Choose agent for card #${c.id}"><svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5 8l7 8 7-8z"/></svg></summary>
      <div class="menu" role="menu"><div class="menu-label">Run #${c.id} with</div>
        ${agents.map(x => `<button type="button" role="menuitemradio" class="${pc(x.key)}" aria-checked="${x.key === sug}" data-run="${c.id}" data-agent="${x.key}">${initials(x.key)}${esc(x.name)}${x.key === sug ? '<span class="sug">suggested</span>' : ""}</button>`).join("")}
        ${p.chrome ? `<div class="menu-label chrome">Chrome is on for this project</div>` : ""}
      </div></details></div>`;
}

async function startRun(p, c, agent) {
  try {
    await api("POST", `/api/cards/${c.id}/run`, { agent });
    toast(`${persona(agent).name} started on #${c.id}`, "ok");
  } catch (err) { toast(err.message); }
  if ($("#pane")) boardView(p, $("#pane"));
}

function cardModal(p, c) {
  return c.id ? cardDetail(p, c) : cardForm(p, c);
}

const WHO = a => a === "you" ? "You" : a === "agent" ? "An agent" : a ? persona(a).name : "";
const EVENT_ICON = { created: "plus", moved: "lines", edited: "edit", priority: "warn", waits: "wait", approved: "check", sent_back: "retry" };

function eventItemHTML(e, at) {
  const who = WHO(e.actor), b = who ? `<b>${esc(who)}</b> ` : "";
  const [from, to] = (e.detail || "").split(">");
  const col = k => `<span class="tl-col">${esc(COLNAME[k] || k)}</span>`;
  const text = {
    created: () => (who ? `${b}created this card` : "Card created") + (e.detail ? ` in ${col(e.detail)}` : ""),
    moved: () => `${b}moved it ${col(from)} → ${col(to)}`,
    edited: () => `${b}edited the ${esc(e.detail)}`,
    priority: () => `${b}changed priority ${esc(from)} → <b>${esc(to)}</b>`,
    waits: () => e.detail ? `${b}set it to wait for ${esc(e.detail)}` : `${b}removed what it waits for`,
    approved: () => `${b}approved it`,
    sent_back: () => `${b}sent it back`,
  }[e.kind];
  return `<li class="tl ev-${esc(e.kind)}"><span class="tl-icon">${svg(ICON[EVENT_ICON[e.kind]] || ICON.lines, 13)}</span>
    <div class="tl-main"><div class="tl-text">${text ? text() : `${b}${esc(e.kind)}`}</div>
    ${e.kind === "sent_back" && e.detail ? `<blockquote class="tl-note">${esc(e.detail)}</blockquote>` : ""}
    <time class="tl-time" title="${esc(new Date(at).toLocaleString())}">${esc(clock(at))}</time></div></li>`;
}

function runItemHTML(p, r) {
  const secs = Math.max(0, Math.round(((r.ended_at ? new Date(r.ended_at) : Date.now()) - new Date(r.started_at)) / 1000));
  const live = r.status === "running";
  return `<li class="tl run st-${esc(r.status)}"><span class="tl-icon">${live ? `<span class="live-dot"></span>` : svg(ICON.play, 11, 0, "currentColor")}</span>
    <div class="tl-main"><div class="tl-text"><b>${esc(persona(r.agent).name)}</b> ${live ? "is working on it" : "ran it"} <span class="run-status ${esc(r.status)}">${RUN_STATUS[r.status] || esc(r.status)}</span></div>
    ${r.error && r.status === "error" ? `<div class="tl-err">${esc(r.error)}</div>` : ""}
    <div class="tl-meta"><time title="${esc(new Date(r.started_at).toLocaleString())}">${esc(clock(r.started_at))}</time> · ${dur(secs)}${live ? "" : ` · <span title="${esc(usageTitle(r))}">${tokText(tokTotal(r))}</span>`}${r.session_id ? ` · <a href="#/p/${p.id}/chat/${r.session_id}">Open thread</a>` : ""}</div></div></li>`;
}

function timelineHTML(p, c, d) {
  const items = d.events.map(e => ({ at: e.created_at, e }));
  if (!d.events.some(e => e.kind === "created")) items.push({ at: c.created_at, e: { kind: "created", actor: "", detail: "" } });
  d.runs.forEach(r => items.push({ at: r.started_at, r }));
  items.sort((x, y) => x.at.localeCompare(y.at));
  return items.map(x => x.r ? runItemHTML(p, x.r) : eventItemHTML(x.e, x.at)).join("");
}

function cardDetail(p, c) {
  const onBoard = () => location.hash.startsWith(`#/p/${p.id}/board`);
  const refresh = () => { if (onBoard()) boardView(p, $("#pane")); else route(); };
  const review = c.column === "qa";
  const who = c.agent ? persona(c.agent).name : "";
  const reviewHTML = !review ? "" : `<section class="review">
      <div class="review-head"><span class="pill review-pill">Waiting for your review</span>${c.agent ? `<span class="review-who">${initials(c.agent)}<span>${esc(who)} finished this</span></span>` : `<span class="muted small">No agent ran this card. It was moved here by hand.</span>`}</div>
      ${c.session_id ? `<div class="review-result body" id="reviewResult"><p class="muted">Loading the result…</p></div>
      <a class="btn-link review-thread" href="#/p/${p.id}/chat/${c.session_id}">Open full thread</a>` : ""}
      <div class="review-acts" id="reviewActs">
        <button type="button" id="sendBack">Send back…</button>
        <button type="button" class="primary" id="approve">${svg(ICON.check, 15)}Approve, move to Done</button>
      </div>
      <div class="back-box" id="backBox" hidden>
        <label>What needs fixing?<textarea id="backNote" rows="3" placeholder="For example: TC-02 should also check the lockout after 5 wrong tries"></textarea></label>
        <p class="muted small">${c.session_id ? `${esc(who)} picks this up in the same thread, then moves the card back here for another review.` : "The note is added to the card, and the card goes back to To do."}</p>
        <div class="review-acts"><button type="button" id="backCancel">Cancel</button><button type="button" class="primary" id="backSend">Send back</button></div>
      </div>
    </section>`;
  const runAgent = c.run_agent || suggestAgent(c);
  const canRun = !c.running && !c.blocked && (c.column === "todo" || c.column === "doing");
  const fact = (label, value) => `<div class="cd-fact"><span>${label}</span><div>${value}</div></div>`;
  modal(`<div class="card-detail">
      <div class="cd-head">
        <span class="cd-id">#${c.id}</span><h3>${esc(c.title)}</h3>
        <div class="cd-tags"><span class="tag col-tag col-${esc(c.column)}">${esc(COLNAME[c.column] || c.column)}</span><span class="tag kind-${esc(c.kind)}">${esc(c.kind)}</span>${c.origin === "schedule" ? `<span class="tag from-sched">${svg(ICON.clock, 12)}Scheduled</span>` : ""}${c.priority !== "normal" ? `<span class="tag prio-${esc(c.priority)}">${esc(c.priority)}</span>` : ""}${c.blocked ? `<span class="tag wait-tag">${svg(ICON.wait, 12)}waiting</span>` : ""}${c.running ? `<span class="pill live"><span class="live-dot"></span>${esc(persona(c.agent).name)} working</span>` : ""}</div>
      </div>
      <div class="cd-grid">
        <div class="cd-main">
          ${reviewHTML}
          <section class="cd-sec"><h4>Details</h4>${(c.body || "").trim() ? `<div class="cd-body body">${md(c.body)}</div>` : `<p class="muted">No details yet. <button type="button" class="link-btn" data-edit>Add details</button></p>`}</section>
          <section class="cd-facts">
            ${fact("Waits for", (c.waits_for || []).length ? c.waits_for.map(id => `<button type="button" class="card-ref" data-card="${id}">#${id}</button>`).join(" ") : `<span class="muted">Nothing</span>`)}
            ${fact("Runs with", c.run_agent ? `<span class="cd-agent">${initials(c.run_agent)}${esc(persona(c.run_agent).name)}</span>` : `<span class="muted">Picked when you run it</span>`)}
            ${fact("Created", `<span title="${esc(new Date(c.created_at).toLocaleString())}">${esc(ago(c.created_at))}</span>`)}
            ${c.session_id ? fact("Thread", `<a href="#/p/${p.id}/chat/${c.session_id}">Open agent thread</a>`) : ""}
          </section>
        </div>
        <aside class="cd-side" aria-label="Activity">
          <div class="cd-side-head"><h4>Activity</h4><span class="muted small" id="cdUsage"></span></div>
          <ol class="timeline" id="timeline"><li class="muted small">Loading…</li></ol>
        </aside>
      </div>
      <div class="actions">
        <button type="button" class="danger" id="delCard">Delete</button>
        <span class="grow"></span>
        ${canRun ? `<button type="button" id="cdRun">${svg(ICON.play, 11, 0, "currentColor")}Run with ${esc(persona(runAgent).name)}</button>` : ""}
        <button type="button" data-close>Close</button>
        <button type="button" class="primary" data-edit>${svg(ICON.edit, 15)}Edit</button>
      </div>
    </div>`, (el, close) => {
    markSeen("cards", c.id);
    if (review) mountReview(el, close, p, c, refresh);
    $$("[data-edit]", el).forEach(b => b.onclick = () => cardForm(p, c));
    const run = $("#cdRun", el);
    if (run) run.onclick = () => { close(); startRun(p, c, runAgent); };
    $("#delCard", el).onclick = async () => {
      if (!(await askConfirm({ title: `Delete card #${c.id}?`, body: c.title, ok: "Delete", danger: true }))) { cardDetail(p, c); return; }
      if (!(await attempt(() => api("DELETE", `/api/cards/${c.id}`)))) return;
      if (onBoard()) boardView(p, $("#pane")); else route();
    };
    let cards = [];
    api("GET", `/api/projects/${p.id}/cards`).then(cs => {
      cards = cs;
      if (!el.isConnected) return;
      linkCards(el, cs, ".cd-body, .tl-note");
      $$(".cd-facts .card-ref", el).forEach(b => { const o = cs.find(x => x.id === +b.dataset.card); if (o) { b.title = `${o.title} · ${COLNAME[o.column] || o.column}`; b.classList.toggle("done", o.column === "done"); } });
    }).catch(() => {});
    $(".card-detail", el).addEventListener("click", e => {
      const ref = e.target.closest(".card-ref");
      if (!ref) return;
      const o = cards.find(x => x.id === +ref.dataset.card);
      if (o) cardDetail(p, o); else toast("This card no longer exists.", "err");
    });
    const tl = $("#timeline", el);
    const load = async () => {
      const d = await api("GET", `/api/cards/${c.id}/activity`).catch(() => null);
      if (!d || !tl.isConnected) return;
      const stick = tl.scrollHeight - tl.scrollTop - tl.clientHeight < 40;
      tl.innerHTML = timelineHTML(p, c, d);
      if (stick) tl.scrollTop = tl.scrollHeight;
      $("#cdUsage", el).textContent = d.usage.runs ? `${d.usage.runs} run${d.usage.runs > 1 ? "s" : ""} · ${tokText(tokTotal(d.usage))}` : "";
      if (d.runs.some(r => r.status === "running")) setTimeout(load, 3000);
    };
    load();
  }, { cls: "wide xwide" });
}

function cardForm(p, c) {
  const isNew = !c.id;
  const onBoard = () => location.hash.startsWith(`#/p/${p.id}/board`);
  const refresh = () => { if (onBoard()) boardView(p, $("#pane")); else route(); };
  modal(`<form class="form" id="cardForm">
      <h3>${isNew ? "New card" : "Edit card #" + c.id}${isNew && !onBoard() ? ` <span class="muted small">in ${esc(p.name)}</span>` : ""}</h3>
      ${isNew ? `<div class="tpl-pick"><label>Start from<select id="tplPick"><option value="">Blank card</option></select></label><div class="tpl-fill" id="tplFillBox" hidden></div></div>` : ""}
      <label>Title<input name="title" required value="${esc(c.title)}"></label>
      <div class="row2">
        <label>Kind<select name="kind">${(state.meta.kinds || ["task", "story", "bug"]).map(k => `<option ${c.kind === k ? "selected" : ""}>${k}</option>`).join("")}</select></label>
        <label>Priority<select name="priority">${(state.meta.priorities || ["low", "normal", "high", "urgent"]).map(k => `<option ${c.priority === k ? "selected" : ""}>${k}</option>`).join("")}</select></label>
      </div>
      <label><span>Details <span class="muted">· markdown</span></span><textarea name="body" rows="9">${esc(c.body)}</textarea></label>
      <div class="deps-box">
        <div class="deps-row"><span class="deps-label">Waits for</span><div class="dep-chips" id="depChips"></div>
          <select id="depAdd" aria-label="Add a card this one waits for"><option value="">Add a card…</option></select></div>
        <label class="deps-run">Runs with <span class="muted" id="depRunHint"></span>
          <select name="run_agent"><option value="">Pick when I run it</option>${state.meta.personas.filter(x => x.key !== "lead").map(x => `<option value="${x.key}" ${c.run_agent === x.key ? "selected" : ""}>${esc(x.name)}</option>`).join("")}</select></label>
      </div>
      <div class="actions">
        <span class="grow"></span>
        ${isNew ? `<button type="button" data-close>Cancel</button>` : `<button type="button" id="backDetail">Cancel</button>`}
        <button class="primary">${isNew ? "Add card" : "Save"}</button>
      </div>
    </form>`, (el, close) => {
    $("[name=title]", el).focus();
    const back = $("#backDetail", el);
    if (back) back.onclick = () => cardDetail(p, c);
    const deps = [...(c.waits_for || [])];
    let others = [];
    const drawDeps = () => {
      const name = id => others.find(x => x.id === id);
      $("#depChips", el).innerHTML = deps.length ? deps.map(id => {
        const o = name(id);
        return `<span class="dep-chip${o && o.column === "done" ? " done" : ""}" title="${o ? esc(COLNAME[o.column] || o.column) : ""}">#${id}${o ? " " + esc(o.title) : ""}<button type="button" data-undep="${id}" aria-label="Stop waiting for #${id}">×</button></span>`;
      }).join("") : `<span class="muted small">Nothing. It can start any time.</span>`;
      $("#depAdd", el).innerHTML = `<option value="">Add a card…</option>` + others.filter(o => o.id !== c.id && !deps.includes(o.id))
        .map(o => `<option value="${o.id}">#${o.id} ${esc(o.title)}${o.column === "done" ? " (done)" : ""}</option>`).join("");
      $("#depRunHint", el).textContent = deps.length ? "(starts by itself when they're all done)" : "";
      $$("[data-undep]", el).forEach(b => b.onclick = () => { deps.splice(deps.indexOf(+b.dataset.undep), 1); drawDeps(); });
    };
    $("#depAdd", el).onchange = e => { const v = +e.target.value; if (v && !deps.includes(v)) deps.push(v); drawDeps(); };
    drawDeps();
    const pick = $("#tplPick", el);
    if (pick) {
      let tpls = [];
      api("GET", `/api/templates?project=${p.id}`).then(ts => {
        tpls = ts.filter(t => t.kind === "card");
        pick.innerHTML = `<option value="">Blank card</option>` + tpls.map(t => `<option value="${t.id}">${esc(t.name)}</option>`).join("");
        pick.parentElement.parentElement.hidden = !tpls.length;
      }).catch(() => {});
      const form = $("#cardForm", el);
      const apply = (t, v) => {
        form.title.value = fillTemplate(t.title, v);
        form.body.value = fillTemplate(t.body, v);
        form.kind.value = t.card_kind;
        form.priority.value = t.priority;
        form.run_agent.value = t.agent || "";
        $("#tplFillBox", el).hidden = true;
        form.title.focus();
      };
      pick.onchange = () => {
        const t = tpls.find(x => x.id === +pick.value);
        const box = $("#tplFillBox", el);
        if (!t) { box.hidden = true; return; }
        if (!t.fields.length) { apply(t, {}); return; }
        box.innerHTML = `<p class="tpl-fill-head">Fill in the blanks for “${esc(t.name)}”</p>${tplFieldsHTML(t)}<div class="tpl-fill-acts"><button type="button" class="primary" id="tplApply">Fill the card</button></div>`;
        box.hidden = false;
        $("[data-field]", box).focus();
        $("#tplApply", box).onclick = () => apply(t, tplValues(box));
        $$("[data-field]", box).forEach(i => i.onkeydown = e => { if (e.key === "Enter") { e.preventDefault(); apply(t, tplValues(box)); } });
      };
    }
    api("GET", `/api/projects/${p.id}/cards`).then(cs => { others = cs; drawDeps(); }).catch(() => {});
    $("#cardForm", el).onsubmit = async e => {
      e.preventDefault();
      const f = Object.fromEntries(new FormData(e.target));
      f.waits_for = deps;
      try {
        if (!isNew) {
          const saved = await api("PUT", `/api/cards/${c.id}`, f);
          refresh();
          cardDetail(p, { ...c, ...saved });
          return;
        }
        await api("POST", `/api/projects/${p.id}/cards`, { ...f, column: c.column });
        close();
        if (onBoard()) boardView(p, $("#pane"));
        else { toast(`Added to ${p.name}`, "ok"); if (location.hash.startsWith("#/floor")) route(); }
      } catch (err) { toast(err.message); }
    };
  });
}

const RUN_STATUS = { running: "Working", ok: "Finished", error: "Failed", stopped: "Stopped" };

function mountReview(el, close, p, c, refresh) {
  const box = $("#backBox", el), acts = $("#reviewActs", el), note = $("#backNote", el);
  $("#approve", el).focus();
  if (c.session_id) api("GET", `/api/sessions/${c.session_id}/messages`).then(d => {
    const last = d.messages.filter(m => m.role === "assistant").pop();
    $("#reviewResult", el).innerHTML = last ? md(last.content) : `<p class="muted">The agent left no summary. Open the thread to see what it did.</p>`;
  }).catch(() => { $("#reviewResult", el).innerHTML = `<p class="muted">Couldn't load the result.</p>`; });
  $("#sendBack", el).onclick = () => { box.hidden = false; acts.hidden = true; note.focus(); };
  $("#backCancel", el).onclick = () => { box.hidden = true; acts.hidden = false; };
  const send = async (body, btn, msg) => {
    btn.disabled = true;
    const r = await attempt(() => api("POST", `/api/cards/${c.id}/review`, body));
    btn.disabled = false;
    if (!r) return;
    close();
    toast(msg, "ok");
    refresh();
  };
  $("#approve", el).onclick = e => send({ action: "approve" }, e.currentTarget, `#${c.id} approved, moved to Done`);
  $("#backSend", el).onclick = e => {
    if (!note.value.trim()) { note.focus(); toast("Say what needs fixing"); return; }
    send({ action: "back", note: note.value }, e.currentTarget, c.session_id ? `Sent back to ${persona(c.agent).name}` : "Sent back to To do");
  };
}

function dressDoc(scroll) {
  const doc = $(".art-doc", scroll), toc = $(".art-toc", scroll);
  const first = doc.firstElementChild;
  if (first && first.tagName === "H2") first.classList.add("doc-title");
  const meta = [];
  for (let el = first?.classList.contains("doc-title") ? first.nextElementSibling : first; el && el.tagName === "P" && meta.length < 3; el = el.nextElementSibling) meta.push(el);
  const rows = meta.flatMap(p => p.innerHTML.split(/<br\s*\/?>/i)).map(s => s.trim()).filter(Boolean);
  if (rows.length && rows.every(r => /^<strong>[^<]{1,40}:<\/strong>/.test(r))) {
    const box = document.createElement("dl");
    box.className = "doc-meta";
    box.innerHTML = rows.map(r => { const m = r.match(/^<strong>([^<]+):<\/strong>\s*([\s\S]*)$/); return `<div><dt>${m[1]}</dt><dd>${m[2]}</dd></div>`; }).join("");
    meta[0].before(box);
    meta.forEach(p => p.remove());
    if (box.nextElementSibling?.tagName === "HR") box.nextElementSibling.remove();
  }
  $$("table", doc).forEach(t => { const w = document.createElement("div"); w.className = "table-wrap"; t.before(w); w.appendChild(t); });
  const heads = $$("h3, h4", doc);
  heads.forEach((h, i) => { h.id = "sec-" + i; });
  if (heads.length < 3) return;
  toc.hidden = false;
  toc.innerHTML = `<p>On this page</p>` + heads.map(h => `<button type="button" class="lvl-${h.tagName.toLowerCase()}" data-to="${h.id}">${esc(h.textContent)}</button>`).join("");
  $$("[data-to]", toc).forEach(b => b.onclick = () => document.getElementById(b.dataset.to).scrollIntoView({ behavior: "smooth", block: "start" }));
  const mark = () => {
    const top = scroll.getBoundingClientRect().top + 24;
    let cur = heads[0];
    for (const h of heads) if (h.getBoundingClientRect().top <= top) cur = h;
    $$("[data-to]", toc).forEach(b => b.classList.toggle("on", b.dataset.to === cur.id));
  };
  scroll.addEventListener("scroll", mark, { passive: true });
  mark();
}

let mermaidLoad = null, mmdSeq = 0, mmdTimer = 0;
function loadMermaid() {
  return mermaidLoad ||= new Promise((ok, no) => {
    const tag = document.createElement("script");
    tag.src = "vendor/mermaid.min.js";
    tag.onload = () => ok(window.mermaid);
    tag.onerror = () => { mermaidLoad = null; tag.remove(); no(new Error("diagram viewer failed to load")); };
    document.head.appendChild(tag);
  });
}

let mmdQueue = Promise.resolve();
const mmdTurn = fn => (mmdQueue = mmdQueue.then(fn, fn));
const IMAGE_FONT = "Helvetica, Arial, sans-serif";

function mermaidConfig(font, html) {
  return {
    startOnLoad: false, securityLevel: "strict", theme: "base", fontFamily: font, htmlLabels: html,
    flowchart: { curve: "basis", padding: 14, nodeSpacing: 36, rankSpacing: 48, diagramPadding: 8, htmlLabels: html },
    themeVariables: {
      fontFamily: font, fontSize: "14px", background: "#ffffff",
      primaryColor: "#f5f6f8", primaryBorderColor: "#c9ced6", primaryTextColor: "#1f2430",
      secondaryColor: "#eef2f7", tertiaryColor: "#fafbfc", lineColor: "#8a93a3", textColor: "#1f2430",
      clusterBkg: "#fafbfc", clusterBorder: "#e1e5ea", titleColor: "#4a5262", edgeLabelBackground: "#ffffff",
      nodeTextColor: "#1f2430", noteBkgColor: "#fff8e1", noteBorderColor: "#ead9a4",
    },
  };
}

function drawDiagrams() {
  return mmdTurn(async () => {
    const boxes = $$(".mmd:not(.drawn)").filter(b => !b.closest(".streaming, .typing"));
    if (!boxes.length) return;
    let m;
    try { m = await loadMermaid(); } catch { return; }
    m.initialize(mermaidConfig(getComputedStyle(document.body).fontFamily, true));
    for (const box of boxes) {
      if (!box.isConnected || box.classList.contains("drawn")) continue;
      box.classList.add("drawn");
      const id = `mmd${++mmdSeq}`;
      try {
        const { svg: out } = await m.render(id, $("code", box).textContent);
        box.insertAdjacentHTML("afterbegin", `<div class="mmd-svg">${out}</div><div class="mmd-tools"><button type="button" data-mmd="copy">${svg(ICON.copy, 13)}Copy image</button><button type="button" data-mmd="code">Code</button><button type="button" class="icon" data-full title="Open full size" aria-label="Open diagram full size">${svg(ICON.expand, 13)}</button></div>`);
        box.classList.add("ok");
        $("[data-mmd=code]", box).onclick = e => { e.currentTarget.textContent = box.classList.toggle("show-code") ? "Diagram" : "Code"; };
        $("[data-mmd=copy]", box).onclick = () => copyDiagram(box);
      } catch (err) {
        document.getElementById(`d${id}`)?.remove();
        box.insertAdjacentHTML("afterbegin", `<p class="mmd-err">Couldn't draw this diagram: ${esc(String(err?.message || err).split("\n")[0])}</p>`);
      }
    }
  });
}

let interCSS = null;
async function imageFontCSS() {
  if (interCSS === null) {
    try {
      const buf = new Uint8Array(await (await fetch("fonts/inter.woff2")).arrayBuffer());
      let bin = "";
      for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000));
      interCSS = `@font-face { font-family: "Inter"; font-weight: 400 700; src: url(data:font/woff2;base64,${btoa(bin)}) format("woff2"); }`;
    } catch { interCSS = ""; }
  }
  return interCSS;
}

const IMAGE_CSS = `svg { font-family: Inter, ${IMAGE_FONT}; font-size: 14px; color: #1f2430; }
foreignObject div, foreignObject span, foreignObject p { margin: 0; line-height: 1.5; overflow-wrap: normal; word-break: normal; font-family: Inter, ${IMAGE_FONT}; color: #1f2430; }
.node rect { rx: 8px; } .cluster rect { rx: 10px; }
.cluster-label, .cluster-label p, .edgeLabel, .edgeLabel p { color: #4a5262; }
.edgeLabel rect, .labelBkg { fill: #ffffff; background: #ffffff; }`;

async function svgToPNG(text, w, h) {
  const img = new Image();
  await new Promise((ok, no) => { img.onload = ok; img.onerror = () => no(new Error("Couldn't turn the diagram into an image")); img.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(text); });
  const pad = 24, k = 2, c = document.createElement("canvas");
  c.width = (w + pad * 2) * k;
  c.height = (h + pad * 2) * k;
  const g = c.getContext("2d");
  g.fillStyle = "#ffffff";
  g.fillRect(0, 0, c.width, c.height);
  g.drawImage(img, pad * k, pad * k, w * k, h * k);
  return new Promise((ok, no) => c.toBlob(b => (b ? ok(b) : no(new Error("Couldn't turn the diagram into an image"))), "image/png"));
}

function sizedSVG(el) {
  const vb = el.viewBox.baseVal, w = Math.ceil(vb.width), h = Math.ceil(vb.height);
  el.setAttribute("width", w);
  el.setAttribute("height", h);
  el.style.removeProperty("max-width");
  return { w, h };
}

async function screenDiagramPNG(box) {
  const el = $(".mmd-svg svg", box).cloneNode(true);
  const style = document.createElementNS("http://www.w3.org/2000/svg", "style");
  style.textContent = (await imageFontCSS()) + IMAGE_CSS;
  el.prepend(style);
  const { w, h } = sizedSVG(el);
  return svgToPNG(new XMLSerializer().serializeToString(el), w, h);
}

function plainDiagramPNG(src) {
  return mmdTurn(async () => {
    const m = await loadMermaid();
    m.initialize(mermaidConfig(IMAGE_FONT, false));
    const id = `mmdx${++mmdSeq}`;
    let out;
    try { ({ svg: out } = await m.render(id, src)); } finally { document.getElementById(`d${id}`)?.remove(); }
    const el = new DOMParser().parseFromString(out, "image/svg+xml").documentElement;
    const { w, h } = sizedSVG(el);
    return svgToPNG(new XMLSerializer().serializeToString(el), w, h);
  });
}

async function diagramPNG(box) {
  try { return await screenDiagramPNG(box); } catch { return plainDiagramPNG($("code", box).textContent); }
}

async function copyDiagram(box) {
  const png = diagramPNG(box);
  try {
    await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]);
    toast("Diagram copied as image", "ok");
  } catch {
    try {
      const a = document.createElement("a");
      a.href = URL.createObjectURL(await png);
      a.download = "diagram.png";
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      toast("Couldn't copy, so the image was downloaded", "ok");
    } catch (err) {
      toast(err.message || "Couldn't copy the diagram");
    }
  }
}

new MutationObserver(muts => {
  if (!muts.some(m => [...m.addedNodes].some(n => n.nodeType === 1 && !n.closest("#side")))) return;
  clearTimeout(mmdTimer);
  mmdTimer = setTimeout(() => { drawDiagrams(); decorateBlocks(); }, 150);
}).observe(document.documentElement, { childList: true, subtree: true });

function kb(n) {
  if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + " MB";
  return n < 1024 ? n + " B" : (n / 1024).toFixed(n < 10240 ? 1 : 0) + " KB";
}

function artViewHTML(x) {
  const raw = `/api/artifacts/${x.id}/raw`;
  return `<div class="art-head">
      <div class="who"><b class="title">${esc(x.title)}</b><span class="sub"><i class="tag kind-${x.kind}">${x.kind}</i> updated ${ago(x.updated_at)} · ${kb(x.size)}${artFrom(x)}</span></div>
      <div class="right">
        ${x.kind === "markdown" ? `<button type="button" id="artCopy">${svg(ICON.copy, 15)}Copy</button>` : document.documentElement.classList.contains("native-mac") ? "" : `<a class="btn" href="${raw}" target="_blank" rel="noopener">${svg(ICON.open, 15)}Open</a>`}
        <a class="btn" href="${raw}?download" download>${svg(ICON.download, 15)}Download</a>
        <button type="button" id="artRename">Rename</button>
        <button type="button" class="icon danger" id="artDel" title="Delete artifact" aria-label="Delete artifact">${svg(ICON.trash, 15)}</button>
        <span class="art-sep" aria-hidden="true"></span>
        <button type="button" class="icon" id="artFull" title="Full screen" aria-label="Full screen" aria-pressed="false">${svg(ICON.expand, 15)}</button>
        <button type="button" class="icon" id="artClose" title="Close" aria-label="Close artifact">${svg(ICON.x, 15)}</button>
      </div></div>
    ${x.kind === "markdown" ? `<div class="art-scroll"><article class="art-doc body">${md(x.content)}</article><nav class="art-toc" aria-label="On this page" hidden></nav></div>` : `<iframe class="art-frame" title="${esc(x.title)}" sandbox="allow-scripts allow-popups allow-modals allow-forms allow-downloads" referrerpolicy="no-referrer" src="${raw}"></iframe>`}`;
}

function artFrom(x, here) {
  return x.session_id && x.session_id !== here ? ` · from <a href="#/p/${x.project_id}/chat/${x.session_id}">${esc(x.session_title || "a chat")}</a>` : "";
}

function findArtifact(list, title, session) {
  const cut = title.endsWith("…") ? title.slice(0, -1) : "";
  const hits = list.filter(x => (cut ? x.title.startsWith(cut) : x.title === title));
  return hits.find(x => x.session_id === session) || hits[0];
}

async function artDrawer(p, chat, opts = {}) {
  $(".art-drawer", chat)?.remove();
  const d = document.createElement("aside");
  d.className = "art-drawer";
  d.dataset.pid = p.id;
  d.setAttribute("aria-label", "Artifacts");
  chat.appendChild(d);
  const close = () => { d.remove(); };
  const closeBtn = `<button type="button" class="icon" data-drawer="close" aria-label="Close artifacts">${svg(ICON.x, 15)}</button>`;
  let sig = "", open = null;
  const fetchList = async () => {
    const list = await api("GET", `/api/projects/${p.id}/artifacts`);
    sig = JSON.stringify(list.map(x => [x.id, x.title, x.updated_at]));
    return list;
  };
  const drawList = list => {
    open = null;
    d.innerHTML = `<div class="art-drawer-head"><b>Artifacts</b>${closeBtn}</div>
      <div class="art-drawer-list">${list.map(x => `<button type="button" class="art-row ${x.session_id === opts.session ? "here" : ""}" data-art="${x.id}"><b>${esc(x.title)}</b><span><i class="tag kind-${x.kind}">${x.kind}</i> ${ago(x.updated_at)} · ${kb(x.size)}${x.session_id === opts.session ? " · this chat" : ""}</span></button>`).join("") || `<div class="empty small"><p>Nothing saved yet.</p></div>`}</div>`;
    $("[data-drawer=close]", d).onclick = close;
    $$("[data-art]", d).forEach(b => b.onclick = () => showOne(+b.dataset.art));
  };
  const showList = async () => {
    try { drawList(await fetchList()); } catch (err) { d.innerHTML = `<div class="art-drawer-head"><b>Artifacts</b>${closeBtn}</div><div class="empty small"><p>${esc(err.message)}</p></div>`; $("[data-drawer=close]", d).onclick = close; }
  };
  const showOne = async id => {
    let x;
    try { x = await api("GET", `/api/artifacts/${id}`); } catch (err) { toast(err.message, "err"); return; }
    if (!d.isConnected) return;
    const top = $(".art-scroll", d)?.scrollTop || 0;
    open = x;
    d.innerHTML = `<div class="art-drawer-head"><button type="button" data-drawer="back">← Back</button><a class="btn" href="#/p/${p.id}/artifacts/${x.id}" target="_blank" rel="noopener" title="Open in a new tab">${svg(ICON.open, 15)}Full page</a>${closeBtn}</div>
      <div class="art-drawer-view"><div class="art-head"><div class="who"><b class="title">${esc(x.title)}</b><span class="sub">updated ${ago(x.updated_at)}${artFrom(x, opts.session)}</span></div>${x.kind === "markdown" ? `<div class="right"><button type="button" id="drawerCopy">${svg(ICON.copy, 15)}Copy</button></div>` : ""}</div>${x.kind === "markdown" ? `<div class="art-scroll"><article class="art-doc body">${md(x.content)}</article></div>` : `<iframe class="art-frame" title="${esc(x.title)}" sandbox="allow-scripts allow-popups allow-modals allow-forms allow-downloads" referrerpolicy="no-referrer" src="/api/artifacts/${x.id}/raw"></iframe>`}</div>`;
    const scroll = $(".art-scroll", d);
    if (scroll) scroll.scrollTop = top;
    $("[data-drawer=close]", d).onclick = close;
    $("[data-drawer=back]", d).onclick = showList;
    const copy = $("#drawerCopy", d);
    if (copy) copy.onclick = () => navigator.clipboard.writeText(x.content).then(() => toast("Copied", "ok"), () => toast("Copy failed"));
  };
  d._refresh = async () => {
    const was = sig;
    const list = await fetchList().catch(() => null);
    if (!list || sig === was || !d.isConnected) return;
    if (!open) return drawList(list);
    const now = list.find(x => x.id === open.id);
    if (!now) return drawList(list);
    if (now.updated_at !== open.updated_at || now.title !== open.title) showOne(open.id);
  };
  let list;
  try { list = await fetchList(); } catch { return showList(); }
  const hit = opts.title && findArtifact(list, opts.title, opts.session);
  if (hit) return showOne(hit.id);
  if (opts.title) toast("That artifact no longer exists.", "err");
  drawList(list);
}

function setArtFull(view, on) {
  view.classList.toggle("art-full", on);
  document.body.classList.toggle("art-full-on", on);
  const b = $("#artFull", view);
  if (!b) return;
  b.innerHTML = svg(on ? ICON.shrink : ICON.expand, 15);
  b.title = on ? "Exit full screen (Esc)" : "Full screen";
  b.setAttribute("aria-label", b.title);
  b.setAttribute("aria-pressed", on);
}

async function artifactsView(p, pane, aid) {
  document.body.classList.remove("art-full-on");
  const list = await api("GET", `/api/projects/${p.id}/artifacts`);
  state.artSig = JSON.stringify(list.map(x => [x.id, x.title, x.updated_at]));
  if (!aid && list.length) { location.replace(`#/p/${p.id}/artifacts/${list[0].id}`); return; }
  pane.innerHTML = `<div class="skills arts">
    <div class="skill-list">${list.map(x => `<a href="#/p/${p.id}/artifacts/${x.id}" class="${x.id === aid ? "on" : ""}"><b>${esc(x.title)}</b><span><i class="tag kind-${x.kind}">${x.kind}</i> ${ago(x.updated_at)} · ${kb(x.size)}</span></a>`).join("")
      || `<div class="empty small"><p>Nothing saved yet.</p></div>`}</div>
    <div class="art-view" id="artView"><div class="empty"><div class="empty-icon">${svg(ICON.doc, 26)}</div><h3>No artifacts yet</h3><p>Ask an agent for a report, test plan, release note or a small HTML tool. It saves the result here so you can open, download and share it.</p><a href="#/p/${p.id}/chat">Go to chat</a></div></div>
  </div>`;
  if (!aid) return;
  let x;
  try { x = await api("GET", `/api/artifacts/${aid}`); } catch (err) { location.replace(`#/p/${p.id}/artifacts`); return; }
  if (x.project_id !== p.id) { location.replace(`#/p/${p.id}/artifacts`); return; }
  const view = $("#artView");
  view.innerHTML = artViewHTML(x);
  if (x.kind === "markdown") dressDoc($(".art-scroll", view));
  const copy = $("#artCopy");
  if (copy) copy.onclick = () => navigator.clipboard.writeText(x.content).then(() => toast("Copied", "ok"), () => toast("Copy failed"));
  $("#artRename").onclick = async () => {
    const t = await askText({ title: "Rename artifact", label: "Title", value: x.title });
    if (t && (await attempt(() => api("PATCH", `/api/artifacts/${x.id}`, { title: t })))) artifactsView(p, pane, x.id);
  };
  const full = $("#artFull");
  full.onclick = () => setArtFull(view, !view.classList.contains("art-full"));
  $("#artClose").onclick = () => { setArtFull(view, false); location.hash = `#/p/${p.id}/chat`; };
  $("#artDel").onclick = async () => {
    if (!(await askConfirm({ title: `Delete “${x.title}”?`, body: "The artifact is removed for good.", ok: "Delete", danger: true }))) return;
    if (!(await attempt(() => api("DELETE", `/api/artifacts/${x.id}`)))) return;
    toast("Artifact deleted", "ok");
    location.hash = `#/p/${p.id}/artifacts`;
  };
}

async function memoryView(p, pane, q = "") {
  const mems = await api("GET", `/api/projects/${p.id}/memories?q=${encodeURIComponent(q)}`);
  const scope = sessionStorage.getItem("memScope") || "all";
  const nProject = mems.filter(m => m.project_id).length, nGlobal = mems.length - nProject;
  const seg = [["all", "All", mems.length], ["project", "Project", nProject], ["global", "Global", nGlobal]];
  pane.innerHTML = `<div class="mem-wrap">
    <aside class="mem-side">
      <form class="mem-add" id="memForm">
        <h4>Add a memory</h4>
        <p class="muted small">Agents read these at the start of every chat and save new ones with <code>remember</code>. <b>Global</b> memories are shared by every project.</p>
        <textarea name="content" rows="6" aria-label="New memory" placeholder="Something every agent should know, e.g. “Staging is https://staging.example.com, test account qa1 / see 1Password”" required></textarea>
        <input name="tags" aria-label="Tags" placeholder="tags (optional), e.g. staging, accounts">
        <div class="row"><label class="check"><input type="checkbox" name="global"><span>Global</span></label><button class="primary">Remember</button></div>
      </form>
      <div class="mem-stats"><div><b>${nProject}</b><span>Project</span></div><div><b>${nGlobal}</b><span>Global</span></div></div>
    </aside>
    <section class="mem-main">
      <div class="mem-tools">
        <label class="search-box">${svg(ICON.search, 16)}<span class="sr-only">Search memory</span><input id="memSearch" type="search" placeholder="Search memory" value="${esc(q)}"></label>
        <div class="mem-seg" role="radiogroup" aria-label="Show">${seg.map(([k, l, n]) => `<button type="button" role="radio" aria-checked="${k === scope}" class="${k === scope ? "on" : ""}" data-scope="${k}">${l}<span>${n}</span></button>`).join("")}</div>
      </div>
      <div class="mems" data-show="${scope}">${mems.map(m => `<article class="mem" data-kind="${m.project_id ? "project" : "global"}">
          <div class="mem-head"><span class="scope ${m.project_id ? "" : "global"}">${m.project_id ? "project" : "global"}</span><span class="info">#${m.id} · ${ago(m.created_at)}</span>
          <button type="button" class="icon del" data-del="${m.id}" title="Forget" aria-label="Forget memory #${m.id}">${svg(ICON.x, 14)}</button></div>
          <div class="mem-text">${md(m.content)}</div>
          ${m.tags ? `<div class="tags">${m.tags.split(",").map(t => `<span>${esc(t.trim())}</span>`).join("")}</div>` : ""}
        </article>`).join("") || (q ? `<div class="empty small"><p>Nothing matches “${esc(q)}”.</p></div>` : `<div class="empty"><div class="empty-icon">${svg(ICON.brain, 26)}</div><h3>No memories yet</h3><p>Add facts every agent should know, like test accounts, staging URLs or how the team writes bugs. Agents save their own too.</p></div>`)}</div>
    </section>
  </div>`;
  $$(".mem-seg [data-scope]", pane).forEach(b => b.onclick = () => {
    sessionStorage.setItem("memScope", b.dataset.scope);
    $(".mems", pane).dataset.show = b.dataset.scope;
    $$(".mem-seg [data-scope]", pane).forEach(x => { const on = x === b; x.classList.toggle("on", on); x.setAttribute("aria-checked", on); });
  });
  $("#memForm").onsubmit = async e => {
    e.preventDefault();
    const f = new FormData(e.target);
    if (!(await attempt(() => api("POST", `/api/projects/${p.id}/memories`, { content: f.get("content"), tags: f.get("tags"), global: !!f.get("global") })))) return;
    toast("Remembered", "ok");
    memoryView(p, pane);
  };
  let t;
  const s = $("#memSearch");
  s.oninput = () => { clearTimeout(t); t = setTimeout(() => memoryView(p, pane, s.value).then(() => { const n = $("#memSearch"); n.focus(); n.setSelectionRange(n.value.length, n.value.length); }), 250); };
  $$("[data-del]", pane).forEach(b => b.onclick = async () => {
    if (!(await askConfirm({ title: "Forget this memory?", body: "Agents will stop seeing it in new chats.", ok: "Forget", danger: true }))) return;
    if (!(await attempt(() => api("DELETE", `/api/memories/${b.dataset.del}`)))) return;
    memoryView(p, pane, q);
  });
}

function projectForm(p) {
  const perms = { default: "Ask first (tools that need approval are skipped)", acceptEdits: "Accept file edits (recommended)", plan: "Plan only, no changes", bypassPermissions: "Allow everything (careful)" };
  const models = state.meta.models || [{ value: "", label: "Claude Code default" }];
  const known = models.some(m => m.value === (p.model || ""));
  return `<section class="section" data-sec="project"><h4>Project</h4>
      <div class="row-name"><div class="emoji-field"><span class="field-label" id="emojiLabel">Emoji</span><input type="hidden" name="emoji" value="${esc(noFlower(p.emoji || ""))}"><button type="button" class="emoji-btn${projDef(p)}" aria-haspopup="dialog" aria-labelledby="emojiLabel">${projIcon(p)}</button></div>
      <label class="grow">Name<input name="name" required value="${esc(p.name)}"></label></div>
      <label>Model
        <select name="model_pick">${models.map(m => `<option value="${esc(m.value)}" ${known && m.value === (p.model || "") ? "selected" : ""}>${esc(m.label)}</option>`).join("")}<option value="__custom" ${known ? "" : "selected"}>Custom model id…</option></select>
      </label>
      <input name="model_custom" aria-label="Custom model id" placeholder="claude-sonnet-5-5" value="${known ? "" : esc(p.model)}" ${known ? "hidden" : ""}>
      <div class="field"><span class="field-label">Folder <span class="muted">Where agents read and write files. Leave empty for a private workspace.</span></span>
        <div class="folder-row"><input name="dir" aria-label="Folder" placeholder="~/Documents/my-project" value="${esc(p.dir)}"><button type="button" class="browse">${svg(ICON.folder, 16)}Browse…</button></div>
      </div>
    </section>
    <section class="section" data-sec="agents"><h4>Agents</h4>
      <label>New chats start with<select name="default_agent"><option value="">Pick an agent each time</option>${state.meta.personas.map(x => `<option value="${x.key}" ${p.default_agent === x.key ? "selected" : ""}>${esc(x.name)}</option>`).join("")}</select></label>
      <label>Agent permissions<select name="permission_mode">${Object.entries(perms).map(([k, v]) => `<option value="${k}" ${(p.permission_mode || "acceptEdits") === k ? "selected" : ""}>${v}</option>`).join("")}</select></label>
      <label class="switch-row"><span><b>Use Chrome</b><small>Agents can open and test web pages in your Chrome with Claude in Chrome. Needs the Claude in Chrome extension.</small></span>
        <span class="switch"><input type="checkbox" role="switch" name="chrome" aria-label="Use Chrome" ${p.chrome ? "checked" : ""}><span class="slider"></span></span></label>
      <div class="browser-pick small muted" aria-live="polite"></div>
      <label>Chrome with an API key<select name="chrome_mode"><option value="" ${!["mine", "test"].includes(p.chrome_mode) ? "selected" : ""}>Separate test browser</option><option value="test" ${p.chrome_mode === "test" ? "selected" : ""}>Separate test Chrome (keeps logins)</option><option value="mine" ${p.chrome_mode === "mine" ? "selected" : ""}>Use my Chrome (keeps logins)</option></select>
        <small class="muted">For runs on your API key. "Separate test Chrome" is a normal Chrome with its own data folder: sign in to test accounts once, they stay; your own Chrome is never touched. "Use my Chrome" needs Full Disk Access for Khinetic in System Settings → Privacy & Security, and remote debugging on at chrome://inspect/#remote-debugging. Without them, agents use a separate test browser.</small></label>
      <label class="switch-row"><span><b>Use my Claude Code setup</b><small>Also load your own MCP servers, plugins, hooks and user settings. Off keeps agents lean: fewer tokens per turn, and your other tools stay out of this project.</small></span>
        <span class="switch"><input type="checkbox" role="switch" name="my_setup" aria-label="Use my Claude Code setup" ${p.my_setup ? "checked" : ""}><span class="slider"></span></span></label>
    </section>
    <section class="section" data-sec="skills"><h4>Import skills</h4>
      <div class="scope-seg" role="radiogroup" aria-label="Add skills to">
        <label><input type="radio" name="skill_scope" value="project" checked><span><b>This project only</b><small>Only this project's agents see them</small></span></label>
        <label><input type="radio" name="skill_scope" value="all"><span><b>All projects</b><small>Shared by every agent</small></span></label>
      </div>
      <div class="skill-pick"></div>
    </section>`;
}

function mountProjectForm(form, pid) {
  const pick = $("[name=model_pick]", form), custom = $("[name=model_custom]", form);
  pick.onchange = () => { custom.hidden = pick.value !== "__custom"; if (!custom.hidden) custom.focus(); };
  const dir = $("[name=dir]", form);
  const box = $(".skill-pick", form);
  const refresh = () => skillPicker(box, dir.value, pid ? pickScopeApi(form, pid) : "/api/skills");
  folderPicker($(".browse", form), dir, refresh, "Choose the project folder");
  let t;
  dir.addEventListener("input", () => { clearTimeout(t); t = setTimeout(refresh, 400); });
  $$("[name=skill_scope]", form).forEach(r => r.addEventListener("change", refresh));
  refresh();
  savedBrowserRow($(".browser-pick", form));
}

async function savedBrowserRow(box) {
  const b = await api("GET", "/api/chrome-browser").catch(() => null);
  if (!box.isConnected || !b) return;
  if (!b.set) { box.textContent = "With more than one browser connected, the agent asks once which to use, then Khinetic remembers it for this Mac."; return; }
  box.innerHTML = `Browser on this Mac: <code>${esc(b.name ? `${b.name} · ${b.hint}` : b.hint)}</code>. Agents use it without asking. <button type="button" class="link">Forget</button>`;
  $("button", box).onclick = async () => {
    try { await api("DELETE", "/api/chrome-browser"); toast("Forgotten. The agent asks next time.", "ok"); savedBrowserRow(box); } catch (err) { toast(err.message); }
  };
}

function folderPicker(btn, input, onPick, prompt = "Choose a folder") {
  btn.onclick = async () => {
    btn.disabled = true;
    try {
      const d = await api("POST", "/api/pick-folder", { start: input.value.trim(), prompt });
      if (d.path) { input.value = d.display; onPick && onPick(); }
    } catch (err) {
      toast(err.message, "err");
      if (input.type !== "hidden") input.focus();
    } finally {
      btn.disabled = false;
    }
  };
}

const GLOBAL_SKILLS = { api: "/api/skills", hash: "#/skills", dir: "" };
const projectScope = p => ({ api: `/api/projects/${p.id}/skills`, hash: `#/p/${p.id}/skills`, dir: p.dir || "", project: p });
const tilde = path => state.meta.home && path.startsWith(state.meta.home) ? "~" + path.slice(state.meta.home.length) : path;

async function skillPicker(box, dir, base = "/api/skills") {
  const src = box.dataset.src || "";
  let d;
  try { d = await api("GET", `${base}/importable?dir=${encodeURIComponent((dir || "").trim())}&src=${encodeURIComponent(src)}`); } catch (err) { box.innerHTML = `<p class="muted small">${esc(err.message)}</p>`; return; }
  const keep = new Set($$("input[data-path]:checked", box).map(x => x.dataset.path));
  const other = `<div class="pick-other"><button type="button" data-other>${svg(ICON.folder, 15)}Other folder…</button>${src ? `<code>${esc(tilde(src))}</code><button type="button" class="icon" data-clear-src title="Remove folder" aria-label="Remove chosen folder">${svg(ICON.x, 13)}</button>` : `<span class="muted small">A plugin folder, a skills folder or one skill</span>`}</div><input type="hidden" data-src-input>`;
  const groups = d.sources.map(sr => {
    const list = d.skills.filter(x => x.source === sr.path);
    if (!list.length) return "";
    return `<div class="pick-group"><div class="pick-src">${esc(sr.label)} <code>${esc(tilde(sr.path))}</code></div>
      ${list.map(x => `<label class="pick" data-q="${esc((x.name + " " + x.description).toLowerCase())}">
        <input type="checkbox" data-path="${esc(x.path)}" ${keep.has(x.path) ? "checked" : ""}>
        <span><b>${esc(x.name)}</b>${x.installed ? `<em>added · tick to update</em>` : ""}<small>${esc(x.description)}</small></span></label>`).join("")}</div>`;
  }).join("");
  box.innerHTML = (d.skills.length > 8 ? `<label class="search-box">${svg(ICON.search, 16)}<span class="sr-only">Filter skills</span><input type="search" data-filter placeholder="Filter ${d.skills.length} skills"></label>` : "")
    + `<div class="pick-scroll">${groups || `<p class="muted small">No skills found in ${d.sources.map(x => `<code>${esc(tilde(x.path))}</code>`).join(", ")}.</p>`}${other}</div>`
    + (d.skills.length ? `<div class="pick-tools"><button type="button" data-all>Select all new</button><button type="button" data-none>Clear</button><span class="muted small" data-count></span></div>` : "");
  const count = () => { const c = $("[data-count]", box); if (c) { const n = $$("input[data-path]:checked", box).length; c.textContent = n ? `${n} selected` : ""; } };
  box.onchange = count;
  const filter = $("[data-filter]", box);
  if (filter) {
    filter.onkeydown = e => { if (e.key === "Enter") e.preventDefault(); };
    filter.oninput = () => {
      const q = filter.value.trim().toLowerCase();
      $$(".pick", box).forEach(l => { l.hidden = q && !l.dataset.q.includes(q); });
      $$(".pick-group", box).forEach(g => { g.hidden = !$$(".pick", g).some(l => !l.hidden); });
    };
  }
  const srcInput = $("[data-src-input]", box);
  srcInput.value = src;
  folderPicker($("[data-other]", box), srcInput, () => { box.dataset.src = srcInput.value; skillPicker(box, dir, base); }, "Choose a folder with skills");
  const clear = $("[data-clear-src]", box);
  if (clear) clear.onclick = () => { box.dataset.src = ""; skillPicker(box, dir, base); };
  const all = $("[data-all]", box);
  if (all) all.onclick = () => { d.skills.forEach(x => { if (!x.installed) $(`input[data-path="${CSS.escape(x.path)}"]`, box).checked = true; }); count(); };
  const none = $("[data-none]", box);
  if (none) none.onclick = () => { $$("input[data-path]", box).forEach(x => (x.checked = false)); count(); };
  count();
}

async function importPicked(root, base, dir) {
  const box = $(".skill-pick", root);
  const paths = $$("input[data-path]:checked", box).map(x => x.dataset.path);
  if (!paths.length) return;
  const r = await api("POST", `${base}/import`, { dir, src: box.dataset.src || "", paths });
  toast(`Imported ${r.imported.length} skill${r.imported.length > 1 ? "s" : ""}` + (r.errors?.length ? ` · ${r.errors.length} failed` : ""), r.errors?.length ? "err" : "ok");
}

function pickScopeApi(form, pid) {
  return $("[name=skill_scope]:checked", form)?.value === "all" ? "/api/skills" : `/api/projects/${pid}/skills`;
}

function projectPayload(form) {
  const f = Object.fromEntries(new FormData(form));
  f.chrome = !!f.chrome;
  f.my_setup = !!f.my_setup;
  f.model = f.model_pick === "__custom" ? (f.model_custom || "").trim() : f.model_pick;
  delete f.model_pick;
  delete f.model_custom;
  delete f.skill_scope;
  return f;
}

function settingsView(p, pane) {
  pane.innerHTML = `<form class="form settings" id="projForm">
    <div class="set-grid"><div class="set-col" id="setMain">${projectForm(p)}</div>
      <div class="set-col" id="setSide"><section class="section" id="projUsage" hidden></section>
        <section class="section" data-sec="instructions"><h4>Agent instructions</h4><p class="muted">Add standing instructions that agents follow in this project only, on top of their built-in roles.</p><div><a class="btn" href="#/agents/${esc(p.default_agent || "lead")}/${p.id}">Edit agent instructions</a></div></section>
        <section class="section danger"><h4>Danger zone</h4><p class="muted">Deleting removes every chat, card and memory in this project.</p>
          <div><button type="button" class="danger" id="delProj">Delete project</button></div></section></div></div>
    <div class="actions set-actions"><span class="grow"></span><button class="primary">Save changes</button></div></form>`;
  $("#projUsage", pane).after($('[data-sec="skills"]', pane));
  mountProjectForm($("#projForm"), p.id);
  loadProjectUsage($("#projUsage"), p);
  $("#projForm").onsubmit = async e => {
    e.preventDefault();
    try {
      const body = projectPayload(e.target);
      await api("PUT", `/api/projects/${p.id}`, body);
      await importPicked(e.target, pickScopeApi(e.target, p.id), body.dir);
      await loadProjects();
      toast("Saved", "ok");
      route();
    } catch (err) { toast(err.message); }
  };
  $("#delProj").onclick = async () => {
    if (!(await askConfirm({ title: `Delete “${p.name}”?`, body: "Every chat, card and memory in this project is removed. This cannot be undone.", ok: "Delete project", danger: true }))) return;
    if (!(await attempt(() => api("DELETE", `/api/projects/${p.id}`)))) return;
    toast(`Deleted ${p.name}`, "ok");
    await loadProjects();
    location.hash = "#/floor";
  };
}

async function loadProjectUsage(box, p) {
  let d;
  try { d = await api("GET", `/api/projects/${p.id}/usage`); } catch { return; }
  if (!box.isConnected || !d.total.runs) return;
  const cell = (label, u) => `<div class="usage-cell" title="${esc(usageTitle(u))}"><p>${label}</p><b>${tokText(tokTotal(u))}</b><span class="muted small">${u.runs} run${u.runs === 1 ? "" : "s"} · about ${usd(u.cost_usd)}</span></div>`;
  box.innerHTML = `<h4>Usage</h4><p class="muted small">Tokens include cached context. Chats and card runs both count. Dollar amounts are the ${COST_NOTE.toLowerCase()}.</p>
    <div class="usage-grid">${cell("Today", d.today)}${cell("Last 7 days", d.week)}${cell("All time", d.total)}</div>`;
  box.hidden = false;
}

function newProject() {
  modal(`<form class="form" id="np"><h3>New project</h3>${projectForm({ emoji: "" })}
    <div class="actions sticky"><span class="grow"></span><button type="button" data-close>Cancel</button><button class="primary">Create project</button></div></form>`, (el, close) => {
    mountProjectForm($("#np", el));
    $("[name=name]", el).focus();
    $("#np", el).onsubmit = async e => {
      e.preventDefault();
      try {
        const body = projectPayload(e.target);
        const p = await api("POST", "/api/projects", body);
        await importPicked(e.target, pickScopeApi(e.target, p.id), body.dir).catch(err => toast(err.message));
        close();
        await loadProjects();
        location.hash = `#/p/${p.id}/chat`;
      } catch (err) { toast(err.message); }
    };
  }, { cls: "wide" });
}

function importSkillsModal(scope) {
  const where = scope.project ? `this project only (${esc(scope.project.name)})` : "every project";
  modal(`<form class="form" id="imp"><h3>Import skills</h3>
      <p class="muted small lead-in">Copy skills into Khinetic for ${where}. Pick from your Claude Code skills, ${scope.project ? "this project's folder, " : ""}or any other folder.</p>
      <div class="skill-pick"></div>
      <div class="actions sticky"><span class="grow"></span><button type="button" data-close>Cancel</button><button class="primary">Import</button></div></form>`, (el, close) => {
    skillPicker($(".skill-pick", el), scope.dir, scope.api);
    $("#imp", el).onsubmit = async e => {
      e.preventDefault();
      if (!$$(".skill-pick input[data-path]:checked", el).length) { toast("Pick at least one skill"); return; }
      try { await importPicked(e.target, scope.api, scope.dir); close(); route(); } catch (err) { toast(err.message); }
    };
  }, { cls: "wide" });
}

const skillTitle = n => n.replace(/[-_]+/g, " ").replace(/^./, c => c.toUpperCase());

const SETTINGS_TABS = [["settings", "General"], ["skills", "Skills"], ["agents", "Agents"], ["templates", "Templates"]];
const settingsHead = cur => `<header class="page-head row set-head"><h1>Settings</h1><nav class="tabs" aria-label="Settings">${SETTINGS_TABS.map(([k, l]) => `<a href="#/${k}" class="${k === cur ? "on" : ""}" ${k === cur ? 'aria-current="page"' : ""}>${l}</a>`).join("")}</nav></header>`;

function skillLinks(scope, skills, name) {
  return skills.map(s => `<a href="${scope.hash}/${encodeURIComponent(s.name)}" class="sk-link ${s.name === name ? "on" : ""}"><span class="sk-ic sm" aria-hidden="true">${svg(ICON.puzzle, 15)}</span><span class="sk-txt"><b>${esc(skillTitle(s.name))}</b><span>${esc(s.description)}</span></span></a>`).join("");
}

async function skillsView(name, scope = GLOBAL_SKILLS, pane = null) {
  const { dir, skills } = await api("GET", scope.api);
  const acts = `<div class="acts"><button type="button" id="importSkill">Import skills</button><button class="primary" id="newSkill">New skill</button></div>`;
  let shared = [];
  if (scope.project) shared = (await api("GET", "/api/skills")).skills;
  const list = scope.project
    ? `<div class="list-head">This project</div>${skillLinks(scope, skills, name) || `<p class="muted small list-empty">No project skills yet. Import one or make a new one.</p>`}
       <div class="list-head">Shared by all projects</div>${skillLinks({ hash: "#/skills" }, shared, "").replaceAll('class="sk-link ', 'class="sk-link shared ') || `<p class="muted small list-empty">None.</p>`}`
    : skillLinks(scope, skills, name) || `<div class="empty small"><p>No skills yet.</p></div>`;
  const body = `<div class="skills"><div class="skill-list">${list}</div>
    <div class="skill-edit" id="skillEdit"><div class="empty"><div class="empty-icon">${svg(ICON.puzzle, 26)}</div><h3>Pick a skill</h3><p>${scope.project ? "Skills here are only for this project's agents. Shared skills are edited on the main Skills page." : "Choose one on the left to edit it, or make a new one. Every agent can use them."}</p></div></div></div>`;
  if (pane) {
    pane.innerHTML = `<div class="page-head row sub-head"><p class="sub">Only agents in <b>${esc(scope.project.name)}</b> use these, along with the shared skills. Kept in <code>${esc(tilde(dir))}</code>.</p>${acts}</div>${body}`;
  } else {
    $("#main").innerHTML = `${settingsHead("skills")}<header class="page-head row set-sub"><div><p class="sub">Know-how every agent can use, in every project. Skills for one project live in that project's Skills tab.</p><p class="sub small" title="${esc(dir)}">Kept in <code>${esc(tilde(dir))}</code></p></div>${acts}</header>${body}`;
  }
  state.skillDirty = false;
  $("#importSkill").onclick = async () => { if (await confirmDiscard()) importSkillsModal(scope); };
  $("#newSkill").onclick = async () => {
    if (!(await confirmDiscard())) return;
    skillEditor({ name: "", description: "", body: "# Title\n\nSteps the agent should follow…" }, true, scope);
  };
  if (name) {
    if (scope.project && !skills.some(s => s.name === name) && shared.some(s => s.name === name)) { location.replace(`#/skills/${encodeURIComponent(name)}`); return; }
    try { skillEditor(await api("GET", `${scope.api}/${encodeURIComponent(name)}`), false, scope); } catch (e) { toast(e.message); }
  }
}

function skillEditor(s, isNew, scope = GLOBAL_SKILLS) {
  const el = $("#skillEdit");
  el.innerHTML = `<form class="form sk-form" id="skForm">
    <div class="sk-hero">
      <span class="sk-ic" aria-hidden="true">${svg(ICON.puzzle, 22)}</span>
      <div class="sk-id">
        ${isNew
          ? `<label class="sk-name">Name<input name="name" required pattern="[a-z0-9][a-z0-9-]*" placeholder="e.g. release-notes" value="${esc(s.name)}"><span class="muted">Lowercase letters, numbers and dashes.</span></label>`
          : `<h2>${esc(skillTitle(s.name))}</h2><p><code>${esc(s.name)}</code>${scope.project ? ` · <span class="scope-note">${svg(ICON.lock, 13)}Only for ${esc(scope.project.name)}</span>` : " · Every project"}</p><input type="hidden" name="name" value="${esc(s.name)}">`}
      </div>
      ${isNew ? "" : `<button type="button" class="ghost danger-ghost" id="delSkill">Delete</button>`}
    </div>
    <label class="sk-sec">When to use <span class="muted">Agents read this to decide when to pick the skill.</span><textarea name="description" rows="2" required>${esc(s.description)}</textarea></label>
    <div class="sk-sec sk-body">
      <div class="sk-sec-head"><span>Instructions</span><span class="sk-tabs" role="group" aria-label="Show instructions as"><button type="button" data-skv="read" aria-pressed="${!isNew}">Preview</button><button type="button" data-skv="edit" aria-pressed="${isNew}">Edit</button></span></div>
      <div class="sk-read body" ${isNew ? "hidden" : ""}></div>
      <textarea name="body" rows="16" class="mono" aria-label="Instructions in markdown" ${isNew ? "" : "hidden"}>${esc(s.body)}</textarea>
    </div>
    <div class="actions sk-actions"><span class="muted small" id="skState">${isNew ? "New skill" : "Saved"}</span><span class="grow"></span><button class="primary">Save skill</button></div>
  </form>`;
  const ta = $("[name=body]", el), read = $(".sk-read", el);
  const show = v => {
    $$("[data-skv]", el).forEach(b => b.setAttribute("aria-pressed", b.dataset.skv === v));
    if (v === "read") read.innerHTML = md(ta.value || "_Nothing written yet._");
    read.hidden = v !== "read"; ta.hidden = v === "read";
    if (v === "edit") ta.focus();
  };
  $$("[data-skv]", el).forEach(b => b.onclick = () => show(b.dataset.skv));
  if (!isNew) show("read");
  $("#skForm").addEventListener("input", () => { $("#skState").textContent = "Unsaved changes"; });
  state.skillDirty = false;
  $("#skForm").oninput = () => { state.skillDirty = true; };
  if (isNew) $("[name=name]", el).focus();
  $("#skForm").onsubmit = async e => {
    e.preventDefault();
    const f = Object.fromEntries(new FormData(e.target));
    try {
      await api("PUT", `${scope.api}/${encodeURIComponent(f.name)}`, f);
      state.skillDirty = false;
      toast("Saved", "ok");
      const target = `${scope.hash}/${encodeURIComponent(f.name)}`;
      if (location.hash === target) route(); else location.hash = target;
    } catch (err) { toast(err.message); }
  };
  const del = $("#delSkill");
  if (del) del.onclick = async () => {
    if (!(await askConfirm({ title: `Delete skill “${s.name}”?`, body: "It moves to the Khinetic trash folder.", ok: "Delete", danger: true }))) return;
    if (!(await attempt(() => api("DELETE", `${scope.api}/${encodeURIComponent(s.name)}`)))) return;
    state.skillDirty = false;
    toast(`Deleted ${s.name}`, "ok");
    location.hash = scope.hash;
  };
}

async function confirmDiscard() {
  if (!state.skillDirty) return true;
  if (!(await askConfirm({ title: "Discard changes?", body: "You have unsaved changes to this skill.", ok: "Discard", danger: true }))) return false;
  state.skillDirty = false;
  return true;
}

async function loadUpdate(given) {
  const u = given || await api("GET", "/api/update").catch(() => null);
  const box = $("#updateBox");
  state.update = u;
  if (u && u.failed) {
    box.hidden = false;
    box.innerHTML = `<b>The update didn't start</b><small>${esc(u.failed)}</small><button type="button" id="updateOk">OK</button>`;
    $("#updateOk", box).onclick = async () => loadUpdate(await api("POST", "/api/update/dismiss").catch(() => null));
    return;
  }
  const appUpdatesItself = !u?.can_apply && document.documentElement.classList.contains("native-mac");
  if (appUpdatesItself && state.appUpdate) { drawAppUpdate(); return; }
  if (!u || !u.available || appUpdatesItself) { box.hidden = true; return; }
  box.hidden = false;
  box.innerHTML = `<b>Khinetic ${esc(u.latest)} is available</b><small>You have ${esc(u.current)}.</small>${whatsNew(u.latest)}` +
    (u.can_apply ? `<button type="button" class="primary" id="updateNow">Update</button>` : `<small>Run <code>khinetic update</code> in Terminal.</small>`);
  const btn = $("#updateNow", box);
  if (btn) btn.onclick = () => applyUpdate(u);
}

const mb = n => (n / 1048576).toFixed(1);

const updateBar = (got, total) => {
  const pct = total ? Math.min(100, Math.round(got * 100 / total)) : null;
  return { pct, html: `<progress max="100"${pct === null ? "" : ` value="${pct}"`}></progress><small>${total ? `${mb(got)} of ${mb(total)} MB · ${pct}%` : `${mb(got || 0)} MB`}</small>` };
};

function unsentText() {
  const a = document.activeElement;
  if (a?.isContentEditable) return true;
  return $$("textarea, input[type=text], input:not([type])").some(e => e.value.trim() && e.offsetParent !== null && !e.closest("#updateBox, .menu, .side-search"));
}

function appUpdateReply(action) {
  window.__TAURI_INTERNALS__?.invoke("update_reply", { action }).catch(() => {});
}

const RELEASE_PAGE = "https://github.com/yethusoe91/Khinetic/releases/tag/v";
const whatsNew = version => `<a href="${RELEASE_PAGE}${encodeURIComponent(String(version || "").replace(/^v/, ""))}" target="_blank" rel="noopener">What's new</a>`;

function drawAppUpdate() {
  const s = state.appUpdate, box = $("#updateBox");
  box.classList.remove("app-up");
  if (!s) { box.hidden = true; return; }
  const v = esc(s.version || "");
  const bar = updateBar(s.got || 0, s.total || 0);
  const held = s.state === "countdown" && unsentText();
  if (held) appUpdateReply("hold");
  const body = {
    downloading: () => `<b>Downloading Khinetic ${v}…</b>${bar.html}`,
    installing: () => `<b>Installing Khinetic ${v}…</b><progress max="100" value="100"></progress><small>Khinetic restarts by itself when it's done.</small>`,
    waiting: () => `<b>Khinetic ${v} is ready</b><small>Restarts when ${!s.working ? "Khinetic answers again" : s.working === 1 ? "the working agent finishes" : `the ${s.working} working agents finish`}.</small>`,
    countdown: () => `<b>Restarting for Khinetic ${v}${held ? "" : ` in ${s.seconds}s`}</b><small>${held ? "Waiting while you have unsent text. Send or clear it, or restart now." : "Anything unsent is kept waiting first."}</small><span class="side-update-acts"><button type="button" class="primary" data-up="now">Restart now</button><button type="button" data-up="later">Later</button></span>${whatsNew(s.version)}`,
    ready: () => `<b>Khinetic ${v} is ready</b><small>It starts the next time Khinetic opens.</small><span class="side-update-acts"><button type="button" class="primary" data-up="now">Restart now</button></span>${whatsNew(s.version)}`,
    restarting: () => `<b>Restarting to Khinetic ${v}…</b><small>Back in a few seconds.</small>`,
  }[s.state];
  if (!body) { box.hidden = true; return; }
  box.hidden = false;
  box.classList.add("app-up");
  box.dataset.state = s.state;
  box.style.setProperty("--pct", s.state === "downloading" ? (bar.pct ?? 0) : 100);
  box.innerHTML = body();
  box.title = box.innerText.replace(/\s+/g, " ").trim();
  $$("[data-up]", box).forEach(b => { b.onclick = () => { appUpdateReply(b.dataset.up); if (b.dataset.up === "later") { state.appUpdate = { ...s, state: "ready" }; drawAppUpdate(); } }; });
}

window.khUpdate = s => {
  state.appUpdate = s && s.state !== "idle" ? s : null;
  drawAppUpdate();
};

async function applyUpdate(u) {
  const ok = await askConfirm({ title: `Update to ${u.latest}?`, body: "Khinetic restarts for a few seconds. Your projects and chats stay as they are.", ok: "Update and restart" });
  if (!ok) return;
  const r = await attempt(() => api("POST", "/api/update"));
  if (!r) return;
  const box = $("#updateBox");
  box.innerHTML = `<b>Updating to ${esc(u.latest)}…</b><small>The page reloads when Khinetic is back.</small>`;
  let shown = false;
  const end = Date.now() + 120000;
  let wentDown = false;
  const t = setInterval(async () => {
    const m = await fetch("/api/meta").then(x => x.ok ? x.json() : null).catch(() => null);
    if (!m) wentDown = true;
    if (m && !wentDown) {
      const now = await api("GET", "/api/update").catch(() => null);
      if (now?.got) {
        shown = true;
        box.innerHTML = `<b>Downloading Khinetic ${esc(u.latest)}…</b>${updateBar(now.got, now.total).html}`;
      } else if (shown && now?.updating) box.innerHTML = `<b>Installing Khinetic ${esc(u.latest)}…</b><progress max="100" value="100"></progress><small>The page reloads when Khinetic is back.</small>`;
    }
    if (m && m.version === u.latest) { clearInterval(t); location.reload(); }
    else if (m && wentDown && m.version === u.current) {
      const now = await api("GET", "/api/update").catch(() => null);
      if (now && now.failed) { clearInterval(t); loadUpdate(now); }
    }
    else if (Date.now() > end) { clearInterval(t); box.innerHTML = `<b>Update is taking long</b><small>Check <code>khinetic.log</code> in your data folder, or run <code>khinetic update</code> in Terminal.</small>`; }
  }, 1500);
}

const STATUS_TIP = {
  working: st => `${st.working.length} agent${st.working.length === 1 ? " is" : "s are"} working`,
  waiting: st => [st.review.length && `${st.review.length} card${st.review.length === 1 ? "" : "s"} to review`, st.failed.length && `${st.failed.length} failed`].filter(Boolean).join(", ") + " · needs you",
  done: st => `${st.finished.length} finished · not seen yet`,
  idle: () => "All quiet",
};

async function loadStatus() {
  const st = await api("GET", "/api/status").catch(() => null);
  const brand = $(".brand");
  if (!st || !brand) return;
  brand.dataset.status = st.state;
  brand.title = `Khinetic · ${STATUS_TIP[st.state]?.(st) || st.state}`;
}

async function loadUnseen() {
  state.unseen = await api("GET", "/api/runs/unseen").catch(() => state.unseen);
  drawProjectList();
  loadStatus();
}

async function markSeen(kind, id) {
  const has = state.unseen.some(r => (kind === "sessions" ? r.session_id : r.card_id) === id);
  if (!has) return;
  state.unseen = state.unseen.filter(r => (kind === "sessions" ? r.session_id : r.card_id) !== id);
  drawProjectList();
  await api("POST", `/api/${kind}/${id}/seen`).catch(() => {});
}

const RUN_VERB = { ok: "finished", error: "failed on", stopped: "stopped on" };

function runNotice(r) {
  const who = persona(r.agent).name;
  const what = r.card_id ? `#${r.card_id} ${r.card_title || r.session_title}` : r.session_title;
  const verb = !r.card_id && r.status === "ok" ? "replied in" : RUN_VERB[r.status] || r.status;
  const title = `${who} ${verb} ${what}`;
  const body = [r.project_name, r.status === "error" && r.error ? r.error : "", tokTotal(r) ? tokText(tokTotal(r)) : ""].filter(Boolean).join(" · ");
  return { title, body, href: r.session_id ? `#/p/${r.project_id}/chat/${r.session_id}` : `#/p/${r.project_id}/board` };
}

function onRunFinished(r) {
  const watching = !document.hidden && r.session_id && location.hash === `#/p/${r.project_id}/chat/${r.session_id}`;
  if (watching) { api("POST", `/api/sessions/${r.session_id}/seen`).catch(() => {}); return; }
  loadUnseen();
  const n = runNotice(r);
  if (document.hidden && "Notification" in window && Notification.permission === "granted") {
    const note = new Notification(n.title, { body: n.body, tag: `run-${r.id}`, data: { href: n.href } });
    note.onclick = () => { window.focus(); location.hash = n.href; note.close(); };
  }
  toast(`${n.title}${tokTotal(r) ? " · " + tokText(tokTotal(r)) : ""}`, r.status === "ok" ? "ok" : "err", n.href);
}

const SEARCH_KINDS = [["cards", "Cards"], ["chats", "Chats"], ["artifacts", "Artifacts"], ["memories", "Memory"]];

function markTerms(text, q) {
  const terms = q.split(/\s+/).filter(Boolean).map(t => esc(t).replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const safe = esc(text);
  return terms.length ? safe.replace(new RegExp(`(${terms.join("|")})`, "gi"), "<mark>$1</mark>") : safe;
}

function searchHref(h) {
  const pid = h.project_id ?? (+(sessionStorage.getItem("lastProject") || 0) || state.projects[0]?.id);
  if (h.kind === "card") return `#/p/${pid}/board/${h.id}`;
  if (h.kind === "chat") return `#/p/${pid}/chat/${h.id}`;
  if (h.kind === "artifact") return `#/p/${pid}/artifacts/${h.id}`;
  return `#/p/${pid}/memory`;
}

function searchHitHTML(h, q) {
  const where = h.kind === "memory" && !h.project_id ? "Global" : h.project_name;
  const tag = h.kind === "card" ? COLNAME[h.tag] || h.tag : h.kind === "chat" ? persona(h.tag).name : h.kind === "artifact" ? h.tag : "";
  const title = h.kind === "memory" ? "" : `<b>${h.kind === "card" ? `#${h.id} ` : ""}${markTerms(h.title, q)}</b>`;
  return `<a class="hit" href="${searchHref(h)}" data-kind="${h.kind}" data-q="${esc(q)}">
      ${title}<span class="hit-snip">${markTerms(h.snippet, q)}</span>
      <span class="hit-meta">${esc(where)}${tag ? ` · ${esc(tag)}` : ""} · ${ago(h.updated_at)}</span>
    </a>`;
}

function openSearch() {
  if (!$("#modal").hidden && $("#searchInput")) return $("#searchInput").focus();
  const cur = +(location.hash.match(/^#\/p\/(\d+)/)?.[1] || 0);
  const proj = state.projects.find(p => p.id === cur);
  modal(`<div class="search">
      <h3 class="sr-only">Search</h3>
      <label class="search-box big">${svg(ICON.search, 18)}<span class="sr-only">Search cards, chats, artifacts and memory</span><input id="searchInput" type="search" placeholder="Search cards, chats, artifacts and memory" autocomplete="off"></label>
      ${proj ? `<div class="seg search-scope" role="group" aria-label="Where to search"><button type="button" data-scope="${proj.id}" aria-pressed="true">${esc(proj.name)}</button><button type="button" data-scope="0" aria-pressed="false">All projects</button></div>` : ""}
      <div class="search-results" id="searchResults" aria-live="polite"><p class="muted small">Type at least 2 characters.</p></div>
    </div>`, el => {
    const input = $("#searchInput", el), out = $("#searchResults", el);
    let scope = proj ? proj.id : 0, seq = 0, t;
    const run = async () => {
      const q = input.value.trim();
      const mine = ++seq;
      if ([...q].length < 2) { out.innerHTML = `<p class="muted small">Type at least 2 characters.</p>`; return; }
      let r;
      try { r = await api("GET", `/api/search?q=${encodeURIComponent(q)}${scope ? `&project=${scope}` : ""}`); } catch (err) { if (mine === seq) out.innerHTML = `<p class="muted small">${esc(err.message)}</p>`; return; }
      if (mine !== seq) return;
      const html = SEARCH_KINDS.filter(([k]) => r[k].length).map(([k, label]) => `<section><h4>${label}</h4>${r[k].map(h => searchHitHTML(h, q)).join("")}</section>`).join("");
      out.innerHTML = html || `<p class="muted small">Nothing matches “${esc(q)}”${scope ? ` in ${esc(proj.name)}. <button type="button" class="btn-link" id="searchAll">Search all projects</button>` : "."}</p>`;
      const all = $("#searchAll", out);
      if (all) all.onclick = () => $('[data-scope="0"]', el).click();
    };
    input.oninput = () => { clearTimeout(t); t = setTimeout(run, 180); };
    $$("[data-scope]", el).forEach(b => b.onclick = () => {
      scope = +b.dataset.scope;
      $$("[data-scope]", el).forEach(x => x.setAttribute("aria-pressed", String(x === b)));
      run();
      input.focus();
    });
    out.onclick = e => {
      const a = e.target.closest("a.hit");
      if (a && a.dataset.kind === "memory") sessionStorage.setItem("memQ", a.dataset.q);
    };
    el.onkeydown = e => {
      if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
      const hits = $$("a.hit", out);
      if (!hits.length) return;
      e.preventDefault();
      const i = hits.indexOf(document.activeElement);
      const next = e.key === "ArrowDown" ? (i < 0 ? 0 : Math.min(i + 1, hits.length - 1)) : i <= 0 ? -1 : i - 1;
      (next < 0 ? input : hits[next]).focus();
    };
    input.focus();
  }, { cls: "wide search-modal" });
}

function listen() {
  const es = new EventSource("/api/events");
  es.addEventListener("run", e => onRunFinished(JSON.parse(e.data)));
  es.addEventListener("digest", e => {
    const d = JSON.parse(e.data);
    const bits = [d.ran && `${d.ran} ran`, d.failed && `${d.failed} failed`, d.skipped && `${d.skipped} skipped`, d.tokens && tokText(d.tokens)].filter(Boolean).join(" · ");
    toast(`Overnight: ${bits}`, d.failed ? "err" : "ok");
  });
  es.addEventListener("reminder", e => onReminder(JSON.parse(e.data)));
  es.addEventListener("notes", () => window.padReload?.());
  es.addEventListener("update", () => loadUpdate());
  es.addEventListener("open", () => { loadUnseen(); loadStatus(); });
  es.addEventListener("status", () => { loadStatus(); refreshTasks(); });
  es.addEventListener("changed", e => {
    const { project } = JSON.parse(e.data);
    if (project === state.tasks?.pid) refreshTasks();
    const drawer = $(".art-drawer");
    if (drawer && +drawer.dataset.pid === project) drawer._refresh();
    const m = location.hash.match(/^#\/p\/(\d+)\/(board|memory|artifacts|schedules)/);
    if (!m || +m[1] !== project || !$("#modal").hidden || $(".split details[open]")) return;
    if (m[2] !== "artifacts") return route();
    api("GET", `/api/projects/${project}/artifacts`).then(list => {
      if (JSON.stringify(list.map(x => [x.id, x.title, x.updated_at])) !== state.artSig) route();
    }, () => {});
  });
}

(async function boot() {
  state.meta = await api("GET", "/api/meta");
  $("#claudeWarn").hidden = state.meta.claude;
  $("#newProject").onclick = newProject;
  const dock = $("#chatsDock");
  dock.innerHTML = `${svg(ICON.chat, 18)}<i class="dock-dot" aria-hidden="true"></i>`;
  dock.onclick = e => {
    if (fly.el && fly.byClick) return closeChatFly();
    openChatFly(true);
    $(".fly-search input", fly.el)?.focus();
  };
  dock.addEventListener("mouseenter", () => { clearTimeout(fly.t); if (!fly.el) fly.t = setTimeout(() => openChatFly(false), 120); });
  dock.addEventListener("mouseleave", closeChatFlySoon);
  addEventListener("hashchange", closeChatFly);
  addEventListener("resize", () => fly.el && placeChatFly());
  $("#menuBtn").onclick = () => setSide(!document.body.classList.contains("side-open"));
  $("#sideScrim").onclick = () => setSide(false);
  const setCollapsed = on => {
    document.body.classList.toggle("side-mini", on);
    if (!on) closeChatFly();
    const btn = $("#collapseBtn");
    btn.setAttribute("aria-label", on ? "Expand sidebar" : "Collapse sidebar");
    btn.title = on ? "Expand sidebar" : "Collapse sidebar";
    btn.setAttribute("aria-expanded", String(!on));
  };
  localStorage.removeItem("sideMini");
  const autoCollapse = () => setCollapsed(sideMiniPref());
  autoCollapse();
  addEventListener("hashchange", autoCollapse);
  $("#collapseBtn").onclick = () => {
    const on = !document.body.classList.contains("side-mini");
    localStorage.setItem("sidePref", on ? "mini" : "open");
    setCollapsed(on);
  };
  miniTips($("#side"), { row: "#pinnedList a.rc, #recentList a.rc", text: ".rc-txt", title: ".rc-t", sub: chatTipSub });
  miniTips($("#side"), { row: "#side nav[aria-label=Main] a, #side nav[aria-label=Insights] a", text: ".label", title: ".label", sub: () => "" });
  miniTips($("#side"), { row: "#projectList a", text: ".name", title: ".name", sub: a => (a.dataset.tip || a.title).split(" · ").slice(1).join(" · ") || "Project" });
  $(".skip").onclick = e => { e.preventDefault(); $("#main").focus(); };
  localStorage.removeItem("layout");
  localStorage.removeItem("railPref");
  setupBreaks();
  loadUpdate();
  await loadProjects();
  loadUnseen();
  let lastHash = location.hash;
  window.addEventListener("hashchange", async () => {
    if (state.skillDirty) {
      const want = location.hash;
      history.replaceState(null, "", lastHash || "#/floor");
      setNav();
      if (!(await confirmDiscard())) return;
      location.hash = want;
      return;
    }
    lastHash = location.hash;
    route();
  });
  window.addEventListener("beforeunload", e => { if (state.skillDirty) { e.preventDefault(); e.returnValue = ""; } });
  $("#searchBtn").onclick = openSearch;
  document.addEventListener("keydown", e => {
    trapFocus(e);
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName) || e.target.isContentEditable;
    if (handleShortcut(e, typing)) { e.preventDefault(); return; }
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing && $("#modal").hidden)) { e.preventDefault(); openSearch(); return; }
    if (e.key === "." && (e.metaKey || e.ctrlKey) && $(".focus-btn")) { e.preventDefault(); $(".focus-btn").click(); return; }
    if (e.key !== "Escape") return;
    if (!$("#modal").hidden) { e.preventDefault(); closeModal(); return; }
    const menu = $(".split details[open]");
    if (menu) { e.preventDefault(); menu.open = false; $("summary", menu).focus(); return; }
    if (fly.el) { e.preventDefault(); closeChatFly(); $("#chatsDock").focus(); return; }
    const artFull = $(".art-view.art-full");
    if (artFull) { e.preventDefault(); setArtFull(artFull, false); $("#artFull")?.focus(); return; }
    const drawer = $(".art-drawer");
    if (drawer) { e.preventDefault(); drawer.remove(); return; }
    if (document.body.classList.contains("side-open")) { e.preventDefault(); setSide(false); $("#menuBtn").focus(); return; }
    if (document.body.classList.contains("focus") && !typing) { e.preventDefault(); $(".focus-btn")?.click(); }
  });
  document.addEventListener("click", e => {
  const fold = e.target.closest("[data-fold]");
  if (fold) {
    const body = fold.previousElementSibling, open = !body.classList.contains("open");
    body.classList.toggle("open", open);
    fold.setAttribute("aria-expanded", open);
    fold.textContent = open ? "Show less" : "Show all";
    if (open) openLong.add(+fold.dataset.fold); else openLong.delete(+fold.dataset.fold);
    return;
  }
    const full = e.target.closest("[data-full]");
    if (full) { openFull(full.closest(".blk, .mmd")); return; }
    const diagram = e.target.closest(".mmd:not(.show-code) .mmd-svg");
    if (diagram && !String(getSelection()).trim()) { openFull(diagram.closest(".mmd")); return; }
    const noteBtn = e.target.closest("[data-note]");
    if (noteBtn) { noteFromMessage(noteBtn, noteBtn.dataset.note === "remind"); return; }
    const as = e.target.closest("[data-copy-as]");
    if (as) {
      const jira = as.dataset.copyAs === "jira";
      const text = jira ? window.mdToJira(as.dataset.src) : window.mdToTSV(as.dataset.src);
      navigator.clipboard.writeText(text).then(() => toast(jira ? "Copied for Jira" : "Copied for Sheets", "ok"), () => toast("Copy failed"));
      return;
    }
    const copy = e.target.closest("[data-copy]");
    if (copy) {
      navigator.clipboard.writeText(copy.dataset.copy).then(() => toast("Copied", "ok"), () => toast("Copy failed"));
      return;
    }
    $$(".split details[open]").forEach(d => { if (!d.contains(e.target)) d.open = false; });
  });
  listen();
  route();
  welcomeLook();
})();
