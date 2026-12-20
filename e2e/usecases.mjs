const [,, cdpPort, base, out, files] = process.argv;
const fs = await import("node:fs");
const sleep = ms => new Promise(r => setTimeout(r, ms));
let list; for (let i = 0; i < 50; i++) { try { list = await (await fetch(`http://127.0.0.1:${cdpPort}/json`)).json(); break; } catch { await sleep(200); } }
const ws = new WebSocket(list.find(t => t.type === "page").webSocketDebuggerUrl);
await new Promise(r => ws.onopen = r);
let n = 0; const pend = {};
ws.onmessage = e => { const m = JSON.parse(e.data); if (pend[m.id]) { pend[m.id](m); delete pend[m.id]; } };
const send = (method, params = {}) => new Promise(r => { const id = ++n; pend[id] = r; ws.send(JSON.stringify({ id, method, params })); });
const ev = async js => { const r = await send("Runtime.evaluate", { expression: js, awaitPromise: true, returnByValue: true }); if (r.result?.exceptionDetails) throw new Error("JS: " + (r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text).split("\n")[0]); return r.result.result?.value; };
const waitFor = async (js, what, ms = 8000) => { const end = Date.now() + ms; for (;;) { const v = await ev(js).catch(() => null); if (v) return v; if (Date.now() > end) throw new Error("timed out waiting for " + what); await sleep(150); } };
const shot = async name => fs.writeFileSync(`${out}/${name}.png`, Buffer.from((await send("Page.captureScreenshot", { format: "png" })).result.data, "base64"));
const api = (p, o = {}) => fetch(base + p, { ...o, headers: { "Content-Type": "application/json", Origin: base, ...(o.headers || {}) } }).then(r => r.json());
const go = async hash => { await ev(`location.hash = ${JSON.stringify(hash)}`); await sleep(700); };
const type = async (sel, text) => { await ev(`document.querySelector(${JSON.stringify(sel)}).focus()`); await send("Input.insertText", { text }); };
const enter = () => send("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13 });
const clickText = (sel, text) => ev(`(() => { const b = [...document.querySelectorAll(${JSON.stringify(sel)})].find(x => x.textContent.includes(${JSON.stringify(text)})); if (!b) throw new Error("no " + ${JSON.stringify(text)}); b.click(); return true; })()`);
const toasts = () => ev("[...document.querySelectorAll('.toast')].map(t => t.textContent).join(' | ')");
const results = [];
const uc = async (name, fn) => { const t0 = Date.now(); try { const note = await fn(); results.push({ name, ok: true, note: note || "", s: ((Date.now() - t0) / 1000).toFixed(1) }); } catch (e) { results.push({ name, ok: false, note: e.message, s: ((Date.now() - t0) / 1000).toFixed(1) }); await shot("FAIL-" + name.replace(/\W+/g, "-")).catch(() => {}); } };
const check = (cond, msg) => { if (!cond) throw new Error(msg); };

await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
const ctx = {};

await uc("1 Open app at khinetic.localhost", async () => {
  await send("Page.navigate", { url: base + "/#/floor" });
  await waitFor("document.querySelector('#projectList a')", "sidebar");
  const h = await ev("location.host"); const proj = await ev("document.querySelector('#projectList').textContent");
  check(h.startsWith("khinetic.localhost:"), "host " + h); check(proj.includes("My first project"), "starter project missing");
  await waitFor("document.querySelector('.look-card .theme-pick.on')", "look picker");
  check(await ev("document.querySelector('.look-card .theme-pick.on').dataset.theme") === "sage", "sage not preselected");
  await ev("document.querySelector('.look-card [data-mode=light]').click()");
  check(await ev("document.documentElement.dataset.scheme") === "light", "mode did not apply");
  await ev("document.querySelector('.look-card [data-mode=dark]').click()");
  await ev("document.querySelector('.look-card [data-close]').click()");
  await waitFor("document.querySelector('#modal').hidden", "look picker closed");
  check(await ev("localStorage.getItem('looked')") === "1", "look not remembered");
  await shot("01-floor");
  return `host ${h}, starter project shown, look picker shown once`;
});

await uc("2 Create project 'Shop' from the sidebar", async () => {
  await ev("document.querySelector('#newProject').click()");
  await waitFor("document.querySelector('.modal-card [name=name]')", "project form");
  await type(".modal-card [name=name]", "Shop");
  await ev("document.querySelector('.modal-card form').requestSubmit()");
  await waitFor("/^#\\/p\\/\\d+\\//.test(location.hash) && document.querySelector('h1')?.textContent === 'Shop'", "Shop page");
  ctx.pid = +(await ev("location.hash.match(/^#\\/p\\/(\\d+)/)[1]"));
  check((await ev("document.querySelector('#projectList').textContent")).includes("Shop"), "not in sidebar");
  return `project #${ctx.pid} created and opened`;
});

await uc("3 Lead plans the work, user creates proposed cards", async () => {
  await go(`#/p/${ctx.pid}/chat`);
  await ev("document.querySelector('.newchat summary').click()");
  await ev("document.querySelector('.newchat [data-agent=lead]').click()");
  await waitFor("document.querySelector('#input') && document.querySelector('.chat-head .sub')?.textContent.includes('Lead')", "Lead chat");
  await type("#input", "Plan the login release please");
  await enter();
  await waitFor("document.querySelector('.proposal [data-create]')", "proposal", 10000);
  const rows = await ev("document.querySelectorAll('.proposal .prop-row').length");
  check(rows === 2, `${rows} proposed rows`);
  await shot("03-proposal");
  await ev("document.querySelector('.proposal [data-create]').click()");
  await waitFor("document.querySelectorAll('.proposal .prop-row.made').length === 2", "cards made");
  const cards = await api(`/api/projects/${ctx.pid}/cards`);
  check(cards.length === 2 && cards.every(c => c.column === "todo"), "cards " + JSON.stringify(cards.map(c => c.column)));
  ctx.plan = cards.find(c => c.title === "Write login test plan"); ctx.bug = cards.find(c => c.kind === "bug");
  return `2 cards created in To do (${cards.map(c => "#" + c.id + " " + c.kind).join(", ")}); toast: ${await toasts()}`;
});

await uc("4 Run card with QA from the board, get notified", async () => {
  await go(`#/p/${ctx.pid}/board`);
  await waitFor(`document.querySelector('[data-run="${ctx.plan.id}"][data-agent=qa]')`, "run menu");
  await ev(`document.querySelector('.card[data-id="${ctx.plan.id}"] details summary').click()`);
  await ev(`document.querySelector('[data-run="${ctx.plan.id}"][data-agent=qa]').click()`);
  await waitFor(`[...document.querySelectorAll('.toast')].some(t => t.textContent.includes('QA finished #${ctx.plan.id}'))`, "finished toast", 15000);
  const t = await toasts();
  await waitFor(`document.querySelector('#projectList a[href="#/p/${ctx.pid}/overview"] .unseen-n')?.textContent === '1'`, "unseen badge");
  const c = (await api(`/api/projects/${ctx.pid}/cards`)).find(x => x.id === ctx.plan.id);
  check(c.column === "qa", "card column " + c.column);
  await shot("04-notified");
  return `toast "${t.split(" | ").find(x => x.includes("finished"))}", badge 1, card moved to QA by the agent`;
});

await uc("5 Review: send back, agent fixes, approve", async () => {
  await go(`#/p/${ctx.pid}/board/${ctx.plan.id}`);
  await waitFor("document.querySelector('#reviewResult')?.textContent.includes('test cases')", "review result");
  await waitFor("document.querySelector('#timeline .tl.run .run-status')?.textContent === 'Finished'", "timeline run");
  check(!(await ev(`document.querySelector('#projectList a[href="#/p/${ctx.pid}/overview"] .unseen-n')`)), "badge not cleared");
  await shot("05a-review");
  await ev("document.querySelector('#sendBack').click()");
  await type("#backNote", "Also test the lockout after 5 wrong tries");
  await ev("document.querySelector('#backSend').click()");
  for (let end = Date.now() + 15000; ; await sleep(200)) {
    const r = (await fetch(base + `/api/cards/${ctx.plan.id}/runs`).then(x => x.json())).runs;
    if (r.length === 2 && r.every(x => x.status !== "running")) break;
    if (Date.now() > end) throw new Error("second run did not finish");
  }
  await go(`#/p/${ctx.pid}/board/${ctx.plan.id}`);
  await waitFor("document.querySelectorAll('#timeline .tl.run').length === 2 && document.querySelector('#timeline .ev-sent_back')", "2 runs and the send-back in the timeline");
  const total = await ev("document.querySelector('#cdUsage').textContent");
  const result = await ev("document.querySelector('#reviewResult').textContent");
  check(result.includes("TC-03"), "fix not shown: " + result);
  await shot("05b-second-review");
  await ev("document.querySelector('#approve').click()");
  await sleep(600);
  const c = (await api(`/api/projects/${ctx.pid}/cards`)).find(x => x.id === ctx.plan.id);
  check(c.column === "done", "after approve " + c.column);
  const sessions = (await api(`/api/projects/${ctx.pid}/sessions`)).filter(s => s.card_id === ctx.plan.id);
  check(sessions.length === 1, `${sessions.length} sessions for the card; send-back should reuse the thread`);
  return `runs: ${total}; fix shown; approved to Done; same thread reused`;
});

await uc("6 PM saves a memory", async () => {
  await go(`#/p/${ctx.pid}/chat`);
  await ev("document.querySelector('.newchat summary').click()");
  await ev("document.querySelector('.newchat [data-agent=pm]').click()");
  await waitFor("document.querySelector('.chat-head .sub')?.textContent.includes('PM')", "PM chat");
  ctx.pmChat = +(await ev("location.hash.match(/chat\\/(\\d+)/)[1]"));
  await type("#input", "Please remember the staging login details");
  await enter();
  await waitFor("[...document.querySelectorAll('.msg.assistant .body')].some(b => b.textContent.includes('Saved the staging'))", "reply", 10000);
  await go(`#/p/${ctx.pid}/memory`);
  await waitFor("document.querySelector('.mem-wrap')?.textContent.includes('staging.shop.test')", "memory listed");
  await type("#memForm [name=content]", "Release notes go out every Friday");
  await ev("document.querySelector('#memForm [name=global]').click(); document.querySelector('#memForm').requestSubmit()");
  await waitFor("document.querySelector('.mems')?.textContent.includes('every Friday')", "global memory added");
  await ev("document.querySelector('.mem-seg [data-scope=global]').click()");
  const shown = await ev("[...document.querySelectorAll('.mem')].filter(m => m.offsetParent).map(m => m.dataset.kind).join()");
  check(shown === "global", "global filter shows " + shown);
  await ev("document.querySelector('.mem-seg [data-scope=all]').click()");
  await send("Emulation.setDeviceMetricsOverride", { width: 2400, height: 1300, deviceScaleFactor: 1, mobile: false });
  await sleep(300); await shot("06-memory-wide");
  const used = await ev("Math.round(document.querySelector('.mem-wrap').getBoundingClientRect().width / document.querySelector('#main').getBoundingClientRect().width * 100)");
  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  check(used > 85, "memory page uses only " + used + "% of the width");
  await ev("document.querySelector('.mem[data-kind=global] [data-del]').click()");
  await waitFor("document.querySelector('.modal-card button.danger')", "forget confirm");
  await ev("document.querySelector('.modal-card button.danger').click()");
  await waitFor("!document.querySelector('.mems').textContent.includes('every Friday')", "global memory forgotten");
  return `memory saved by agent and listed; global memory added, filtered and forgotten; page uses ${used}% of a wide screen`;
});

await uc("7 PM writes a QA report artifact", async () => {
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#input')", "chat");
  await type("#input", "Write the QA report for the login release");
  await enter();
  await waitFor("[...document.querySelectorAll('.msg.assistant .body')].some(b => b.textContent.includes('Saved the QA report'))", "reply", 10000);
  await go(`#/p/${ctx.pid}/artifacts`);
  await waitFor("document.querySelector('.skill-list')?.textContent.includes('Login release QA report')", "artifact listed");
  await sleep(800);
  await shot("07-artifact");
  return "artifact saved and listed";
});

await uc("8 QA chat with a pasted screenshot and a log", async () => {
  await go(`#/p/${ctx.pid}/chat`);
  await ev("document.querySelector('.newchat summary').click()");
  await ev("document.querySelector('.newchat [data-agent=qa]').click()");
  await waitFor("document.querySelector('.chat-head .sub')?.textContent.includes('QA')", "QA chat");
  await send("DOM.enable");
  const doc = await send("DOM.getDocument");
  const q = await send("DOM.querySelector", { nodeId: doc.result.root.nodeId, selector: "#fileInput" });
  await send("DOM.setFileInputFiles", { nodeId: q.result.nodeId, files: [`${files}/red.png`, `${files}/app.log`] });
  await waitFor("document.querySelectorAll('#tray .att-chip.ok').length === 2", "uploads");
  await type("#input", "Checkout shows this error, what is wrong?");
  await enter();
  const reply = await waitFor("[...document.querySelectorAll('.msg.assistant .body')].map(b => b.textContent).find(t => t.includes('opened'))", "reply", 10000);
  check(reply.includes("opened 2 files") && reply.includes("Folder access: yes") && !reply.includes("readable=False"), reply);
  await waitFor("document.querySelector('.msg.user .att-img img')?.naturalWidth > 0", "thumbnail");
  await shot("08-attachments");
  return reply.replace(/\s+/g, " ");
});

await uc("9 Search with ⌘K and jump to a card", async () => {
  await go(`#/p/${ctx.pid}/board`);
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "k", code: "KeyK", modifiers: 4, windowsVirtualKeyCode: 75 });
  await waitFor("document.querySelector('#searchInput')", "search box");
  await send("Input.insertText", { text: "lockout" });
  await waitFor("document.querySelector('#searchResults a.hit')", "hits");
  const groups = await ev("[...document.querySelectorAll('#searchResults h4')].map(h => h.textContent + ':' + h.parentElement.querySelectorAll('a.hit').length).join(', ')");
  await shot("09-search");
  await ev("document.querySelector('#searchResults a.hit[data-kind=card]').click()");
  await waitFor(`document.querySelector('.card-detail .cd-id')?.textContent.startsWith('#') && document.querySelector('#timeline .tl')`, "card opened with its timeline");
  const opened = await ev("'Card ' + document.querySelector('.card-detail .cd-id').textContent + ' ' + document.querySelector('.card-detail h3').textContent");
  await ev("document.querySelector('[data-close]')?.click()");
  return `"lockout" → ${groups}; opened ${opened}`;
});

await uc("10 Usage in Settings, Summary and Metrics", async () => {
  await go(`#/p/${ctx.pid}/settings`);
  await waitFor("!document.querySelector('#projUsage').hidden", "usage panel");
  const today = await ev("document.querySelector('#projUsage .usage-cell b').textContent");
  const runs = await ev("document.querySelector('#projUsage .usage-cell .muted').textContent");
  const rep = await api(`/api/projects/${ctx.pid}/usage`);
  const tk = rep.today.input_tokens + rep.today.output_tokens + rep.today.cache_read_tokens + rep.today.cache_write_tokens;
  const tkText = (tk >= 1e6 ? (tk / 1e6).toFixed(1) + "M" : tk >= 1e3 ? Math.round(tk / 1e3) + "k" : String(tk)) + " tokens";
  check(today === tkText, `panel ${today} vs api ${tkText}`);
  await go("#/floor");
  await waitFor("document.querySelector('.proj-tile')", "home project tiles");
  check(!(await ev("document.querySelector('#main').textContent.includes('spent today')")), "floor still shows spend");
  await go(`#/metrics?days=7&project=${ctx.pid}`);
  const mruns = +(await waitFor("document.querySelector('.m-tiles .stat b')?.textContent", "metrics tiles"));
  const m = await api(`/api/metrics?days=7&project=${ctx.pid}`);
  check(mruns === m.runs && mruns > 0, `metrics tile ${mruns} vs api ${m.runs}`);
  check(await ev("document.querySelectorAll('.m-bars').length") >= 2, "charts missing");
  await shot("10-metrics");
  await go("#/summary");
  const chats = +(await waitFor("document.querySelectorAll('.flist a.frow').length || ''", "summary chats"));
  await ev("document.querySelector('.page-head a.btn.icon').click()");
  await waitFor("/#\\/summary\\/\\d{4}-/.test(location.hash) && document.querySelector('.kicker').textContent.startsWith('Yesterday')", "previous day");
  await shot("10-summary");
  await go(`#/p/${ctx.pid}/settings`);
  await waitFor("document.querySelector('[name=my_setup]')", "my setup switch");
  const proj = async () => (await api("/api/projects")).find(x => x.id === ctx.pid);
  check(!(await proj()).my_setup, "lean by default");
  await ev("document.querySelector('[name=my_setup]').click(); document.querySelector('#projForm').requestSubmit()");
  await waitFor(`fetch('/api/projects').then(r => r.json()).then(ps => ps.find(x => x.id === ${ctx.pid})?.my_setup)`, "my setup saved");
  await send("Emulation.setDeviceMetricsOverride", { width: 2400, height: 1300, deviceScaleFactor: 1, mobile: false });
  await sleep(300); await shot("10-settings");
  const setUsed = await ev("Math.round(document.querySelector('#projForm').getBoundingClientRect().width / document.querySelector('#main').getBoundingClientRect().width * 100)");
  const cols = await ev("[...document.querySelectorAll('.set-col')].map(c => [...c.children].map(x => x.dataset.sec || x.id || x.className.split(' ').pop()).join('+')).join(' | ')");
  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false });
  check(setUsed > 85, "settings uses only " + setUsed + "% of the width");
  check(cols === "project+agents | projUsage+skills+instructions+danger", "settings columns " + cols);
  return `Shop today ${today} (${runs}); metrics ${mruns} runs; summary ${chats} chats today, ← goes to yesterday; my setup switch saves`;
});

await uc("11 Ask and steer a working agent", async () => {
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#input')", "chat");
  await type("#input", "Please fill the form for signup");
  await enter();
  await waitFor("!document.querySelector('#stopBtn')?.hidden", "busy", 5000);
  await type("#input", "which form are you on?");
  await enter();
  const side = await waitFor("[...document.querySelectorAll('.btw-a')].map(x => x.textContent).find(t => t.includes('Side answer'))", "btw answer", 10000);
  check(await ev("!document.querySelector('#stopBtn').hidden"), "still working after /btw");
  await type("#input", "Use the billing form instead.");
  await enter();
  await waitFor("[...document.querySelectorAll('.msg.user')].some(m => m.textContent.includes('Use the billing form instead'))", "steer shown", 8000);
  await waitFor("[...document.querySelectorAll('.msg.assistant')].some(m => m.textContent.includes('Switched as you asked'))", "agent followed", 15000);
  await waitFor("document.querySelector('#stopBtn')?.hidden", "idle", 10000);
  const roles = (await api(`/api/sessions/${ctx.pmChat}/messages`)).messages.map(m => m.role + (m.content.includes("billing") ? "*" : ""));
  const steer = roles.lastIndexOf("user*"), reply = roles.lastIndexOf("assistant*");
  check(steer > 0 && reply > steer, `order ${roles.slice(-6).join(",")}`);
  check(roles.includes("btw*") || roles.includes("btw"), "btw saved");
  await shot("11-steer");
  return `question answered aside while working; instruction reached the agent; ${side.slice(0, 40)}…`;
});

await uc("12 Stop a slow agent", async () => {
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#input')", "chat");
  await type("#input", "Do this slow task");
  await enter();
  await waitFor("!document.querySelector('#stopBtn')?.hidden", "busy", 5000);
  await sleep(1000);
  await ev("document.querySelector('#stopBtn').click()");
  await waitFor("[...document.querySelectorAll('.msg.system')].some(m => m.textContent.includes('Stopped'))", "stopped message", 8000);
  await waitFor("document.querySelector('#stopBtn')?.hidden", "idle again");
  return "Stop ended the run; chat shows Stopped. and is usable again";
});

await uc("13 Chain cards: QA starts when the first card is done", async () => {
  const mk = title => api(`/api/projects/${ctx.pid}/cards`, { method: "POST", body: JSON.stringify({ title, kind: "task", priority: "normal", column: "todo" }) });
  const first = await mk("Write checkout stories");
  const next = await mk("Test checkout");
  await go(`#/p/${ctx.pid}/board`);
  await waitFor(`document.querySelector('.card[data-id="${next.id}"]')`, "card on board");
  await ev(`document.querySelector('.card[data-id="${next.id}"] .card-title').click()`);
  await waitFor("document.querySelector('.card-detail [data-edit].primary')", "card detail");
  await ev("document.querySelector('.card-detail [data-edit].primary').click()");
  await waitFor(`document.querySelector('#depAdd option[value="${first.id}"]')`, "waits-for picker");
  await ev(`{ const s = document.querySelector('#depAdd'); s.value = "${first.id}"; s.dispatchEvent(new Event('change')) }`);
  await waitFor("document.querySelector('#depRunHint').textContent.includes('by itself')", "start-with hint");
  await ev("document.querySelector('[name=run_agent]').value = 'qa'");
  await shot("13-waits-for");
  await ev("document.querySelector('#cardForm').requestSubmit()");
  const wait = await waitFor(`document.querySelector('.card[data-id="${next.id}"] .card-wait')?.textContent`, "waits badge");
  check(wait.includes(`Waits for #${first.id}`) && wait.includes("QA starts it"), "badge: " + wait);
  const saved = (await api(`/api/projects/${ctx.pid}/cards`)).find(c => c.id === next.id);
  check(saved.blocked && saved.run_agent === "qa" && saved.waits_for[0] === first.id, "saved " + JSON.stringify(saved));
  await shot("13-board-waiting");
  await api(`/api/cards/${first.id}/move`, { method: "POST", body: JSON.stringify({ column: "done", position: 0 }) });
  await waitFor(`[...document.querySelectorAll('.toast')].some(t => t.textContent.includes('QA finished #${next.id}'))`, "QA finished the chained card", 15000);
  const after = (await api(`/api/projects/${ctx.pid}/cards`)).find(c => c.id === next.id);
  check(after.agent === "qa" && after.column === "qa", "after " + JSON.stringify(after));
  return `#${next.id} waited for #${first.id}; moving #${first.id} to Done started QA on #${next.id} by itself, now in QA`;
});

await uc("14 Templates: a card and a chat prompt", async () => {
  await go("#/templates");
  await waitFor("document.querySelector('#newTpl')", "templates page");
  const starters = await ev("document.querySelectorAll('.skill-list a').length");
  await ev("document.querySelector('#newTpl').click()");
  await waitFor("document.querySelector('#tplForm')", "editor");
  await ev("document.querySelector('#tplForm [name=kind][value=prompt]').click(); document.querySelector('#tplForm').dispatchEvent(new Event('input'))");
  await type("#tplForm [name=name]", "Check a page");
  await ev(`{ const s = document.querySelector('#tplForm [name=project_id]'); s.value = "${ctx.pid}" }`);
  await ev("document.querySelector('#tplForm [name=body]').focus()");
  await type("#tplForm [name=body]", "Open {{url}} and check {{what}}.");
  await waitFor("document.querySelector('#tplFields').textContent.includes('url, what')", "blanks found");
  await shot("14-template-editor");
  await ev("document.querySelector('#tplForm').requestSubmit()");
  await waitFor(`document.querySelectorAll('.skill-list a').length === ${starters + 1} && /#\\/templates\\/\\d+/.test(location.hash)`, "saved");

  await go(`#/p/${ctx.pid}/board`);
  await waitFor("document.querySelector('#newCard')", "board");
  await ev("document.querySelector('#newCard').click()");
  const regId = await waitFor("[...document.querySelectorAll('#tplPick option')].find(o => o.textContent === 'Regression test plan')?.value", "card templates");
  await ev(`{ const s = document.querySelector('#tplPick'); s.value = "${regId}"; s.dispatchEvent(new Event('change')) }`);
  await waitFor("document.querySelector('#tplFillBox [data-field=feature]')", "fill box");
  await type("#tplFillBox [data-field=feature]", "Checkout");
  await ev("document.querySelector('#tplFillBox [data-field=url]').focus()");
  await type("#tplFillBox [data-field=url]", "https://staging.example.com/checkout");
  await ev("document.querySelector('#tplApply').click()");
  const title = await waitFor("document.querySelector('#cardForm [name=title]').value", "title filled");
  check(title === "Regression test: Checkout", "title " + title);
  await shot("14-card-from-template");
  await ev("document.querySelector('#cardForm').requestSubmit()");
  const card = await (async () => { for (let i = 0; i < 30; i++) { const c = (await api(`/api/projects/${ctx.pid}/cards`)).find(x => x.title === "Regression test: Checkout"); if (c) return c; await sleep(100); } })();
  check(card && card.run_agent === "qa" && card.body.includes("staging.example.com/checkout"), "card " + JSON.stringify(card));

  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#tplBtn')", "chat");
  await ev("document.querySelector('#tplBtn').click()");
  await waitFor("[...document.querySelectorAll('#tplMenu [data-tpl]')].some(b => b.textContent.includes('Check a page'))", "prompt menu");
  await shot("14-prompt-menu");
  await ev("[...document.querySelectorAll('#tplMenu [data-tpl]')].find(b => b.textContent.includes('Check a page')).click()");
  await waitFor("document.querySelector('#tplFill [data-field=url]')", "fill dialog");
  await type("#tplFill [data-field=url]", "https://example.com/login");
  await ev("document.querySelector('#tplFill').requestSubmit()");
  const msg = await waitFor("document.querySelector('#input').value", "prompt in message box");
  check(msg === "Open https://example.com/login and check {{what}}.", "message " + msg);
  await ev("document.querySelector('#input').value = ''");
  return `prompt template saved for Shop; card "${title}" made from a starter (runs with QA); chat prompt filled: "${msg}"`;
});

await uc("15 QA + PM: default agent, pin a chat, chat-only layout", async () => {
  await go(`#/p/${ctx.pid}/settings`);
  await waitFor("document.querySelector('[name=default_agent]')", "default agent select");
  await ev("document.querySelector('[name=default_agent]').value = 'qapm'; document.querySelector('#projForm').requestSubmit()");
  await waitFor(`fetch('/api/projects').then(r => r.json()).then(ps => ps.find(x => x.id === ${ctx.pid})?.default_agent === 'qapm')`, "default agent saved");
  await go(`#/p/${ctx.pid}/chat`);
  await waitFor("document.querySelector('.newchat.has-def > button[data-agent=qapm]')", "one-click New");
  const oldHash = await ev("location.hash");
  await ev("document.querySelector('.newchat.has-def > button').click()");
  await waitFor(`location.hash !== ${JSON.stringify(oldHash)} && /chat\\/\\d+$/.test(location.hash) && document.querySelector('.chat-head .sub')?.textContent.includes('QA + PM')`, "QA + PM chat");
  const sid = +(await ev("location.hash.match(/chat\\/(\\d+)$/)[1]"));
  const starters = await waitFor("[...document.querySelectorAll('#starters .starter')].map(b => b.textContent).join(' | ')", "starters");
  check(starters.includes("user story") && starters.includes("test cases"), "starters " + starters);
  await ev("document.querySelector('.chat-more [data-act=pin]').click()");
  await waitFor(`document.querySelector('.sess-group[aria-label=Pinned] .sess[data-sid="${sid}"]')`, "pinned group");
  check((await api(`/api/projects/${ctx.pid}/sessions`)).find(s => s.id === sid)?.pinned, "pin not saved");
  await waitFor(`document.querySelector('#pinnedList a[href$="/chat/${sid}"]') && !document.querySelector('#recentList a[href$="/chat/${sid}"]')`, "pinned chat in main sidebar");
  await shot("15-pinned-qapm");
  check(!(await ev("document.querySelector('.pane-chat').classList.contains('chats-mini')")), "chat list not open by default");
  await ev("document.querySelector('#sessCollapse').click()");
  check(await ev("document.querySelector('.pane-chat').classList.contains('chats-mini')"), "chat list did not collapse");
  await ev(`document.querySelector('.sess[data-sid="${sid}"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`);
  const tip = await waitFor("document.querySelector('.sess-tip')?.textContent", "hover card on collapsed chat");
  check(tip.includes("New chat") && tip.includes("QA + PM") && tip.includes("pinned"), "hover card " + tip);
  await sleep(250); await shot("15-collapsed-hover");
  check(await ev("document.body.classList.contains('side-mini')"), "main sidebar not collapsed on a project page");
  await ev(`document.querySelector('#pinnedList a.rc[href$="/chat/${sid}"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`);
  const sideTip = await waitFor("document.querySelector('.sess-tip')?.textContent", "hover card in collapsed sidebar");
  check(sideTip.includes("New chat") && sideTip.includes("pinned"), "sidebar card " + sideTip);
  await ev(`document.querySelector('#projectList a[href="#/p/${ctx.pid}/overview"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`);
  await waitFor("document.querySelector('.sess-tip')?.textContent.includes('Shop')", "project hover card");
  await sleep(250); await shot("15-sidebar-hover");
  await ev("document.querySelector('#side').dispatchEvent(new MouseEvent('mouseleave'))");
  await go("#/templates");
  check(await ev("document.body.classList.contains('side-mini')"), "sidebar not collapsed by default");
  await go(`#/p/${ctx.pid}/chat/${sid}`);
  await ev("document.querySelector('.sessions').dispatchEvent(new MouseEvent('mouseleave'))");
  check(!(await ev("document.querySelector('.sess-tip')")), "hover card stays after leaving");
  await go("#/settings");
  await waitFor("document.querySelector('#genGrid [data-theme]')", "settings general");
  check(!(await ev("document.querySelector('[data-layout]')")), "layout switch still shown");
  return `New starts QA + PM in one click; chat #${sid} pinned in chat list and main sidebar`;
});

await uc("16 Copy a table for Sheets and Jira, open artifacts from the chat", async () => {
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#input')", "chat");
  await ev("window.__clip = []; navigator.clipboard.writeText = t => { window.__clip.push(t); return Promise.resolve(); }");
  await type("#input", "Show the case table");
  await enter();
  await waitFor("[...document.querySelectorAll('.msg.assistant .body')].some(b => b.querySelector('table'))", "table reply", 10000);
  await waitFor("document.querySelector('.msg.assistant [data-copy-as=tsv]')", "sheets button");
  await ev("document.querySelector('.msg.assistant [data-copy-as=tsv]').closest('.msg').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))");
  await shot("16-copy-actions");
  await ev("const last = [...document.querySelectorAll('.msg.assistant')].pop(); last.querySelector('[data-copy-as=tsv]').click(); last.querySelector('[data-copy-as=jira]').click()");
  const clip = await ev("window.__clip");
  check(clip[0] === "ID\tCase\tResult\nTC-01\tValid login\tpass\nTC-02\tWrong password\tfail", "tsv was " + JSON.stringify(clip[0]));
  check(clip[1].includes("||ID||Case||Result||") && clip[1].includes("|TC-02|Wrong password|fail|") && clip[1].includes("h2. Login test cases"), "jira was " + JSON.stringify(clip[1]));
  const hash = await ev("location.hash");
  await ev("document.querySelector('[data-act=artifacts]').click()");
  await waitFor("document.querySelector('.art-drawer')?.textContent.includes('Login release QA report')", "artifact in drawer");
  await ev("document.querySelector('.art-drawer [data-art]').click()");
  await waitFor("document.querySelector('.art-drawer .art-doc')?.textContent.includes('TC-03')", "artifact opened in drawer");
  check((await ev("location.hash")) === hash, "left the chat");
  await sleep(500);
  await shot("16-artifacts-drawer");
  await ev("document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))");
  await waitFor("!document.querySelector('.art-drawer')", "drawer closed");
  return "Sheets TSV and Jira markup copied; drawer lists and opens the QA report without leaving the chat";
});

const esc = () => send("Input.dispatchKeyEvent", { type: "keyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });

await uc("17 Project overview", async () => {
  await go(`#/p/${ctx.pid}`);
  await waitFor("document.querySelector('#ov .ov-head') && !document.querySelector('#ov[aria-busy]')", "overview");
  const cards = await api(`/api/projects/${ctx.pid}/cards`);
  const big = await ev("document.querySelector('.ov-big').textContent");
  check(big.includes(`${cards.length} card`), "board summary " + big);
  check(await ev(`!!document.querySelector('.ov-list a[href$="/chat/${ctx.pmChat}"]')`), "pm chat not listed");
  check(await ev("[...document.querySelectorAll('.ov-art .rc-t')].some(t => t.textContent.length > 0)"), "artifacts not listed");
  check(await ev("[...document.querySelectorAll('.ov-list .rc-when')].length > 0"), "no times shown");
  await ev("document.querySelector('#ovCard').click()");
  await waitFor("document.querySelector('#cardForm')", "card form from overview");
  await esc();
  await waitFor("document.querySelector('#modal').hidden", "card form closed");
  check(await ev(`document.querySelector('#projectList a[href="#/p/${ctx.pid}/overview"]').classList.contains('on')`), "sidebar project not marked");
  check(await ev("document.querySelectorAll('.ov-feed .feed-row').length > 0"), "activity feed empty");
  check(await ev("document.querySelectorAll('.ov-spend .spend li').length === 7"), "spending chart missing");
  await shot("17-overview");
  return `${cards.length} cards, chats and artifacts listed with times; New card opens the card form`;
});

await uc("18 Chats flyout in the collapsed sidebar", async () => {
  await go(`#/p/${ctx.pid}/board`);
  const wasMini = await ev("document.body.classList.contains('side-mini')");
  if (!wasMini) await ev("document.querySelector('#collapseBtn').click()");
  await waitFor("getComputedStyle(document.querySelector('#chatsDock')).display !== 'none'", "chats button");
  check(await ev("getComputedStyle(document.querySelector('#recentList')).display === 'none'"), "chat icons still listed");
  await ev("document.querySelector('#chatsDock').click()");
  await waitFor("document.querySelector('#chatFly a.rc')", "flyout rows");
  await shot("18-chats-flyout");
  const href = await ev("document.querySelector('#chatFly a.rc').getAttribute('href')");
  await ev("document.querySelector('#chatFly a.rc').click()");
  await waitFor(`location.hash === ${JSON.stringify(href)} && !document.querySelector('#chatFly')`, "opened chat, flyout closed");
  await ev("document.querySelector('#chatsDock').click()");
  await waitFor("document.activeElement?.matches('#chatFly .fly-search input')", "search focused");
  await send("Input.insertText", { text: "zzz-nothing" });
  await waitFor("document.querySelector('#chatFly .fly-empty')?.textContent.includes('zzz-nothing')", "no-match message");
  await esc();
  await waitFor("document.querySelector('#chatFly a.rc') && !document.querySelector('#chatFly input').value", "esc clears search");
  await send("Input.insertText", { text: "QA" });
  await waitFor("document.querySelector('#chatFly .fly-label')?.textContent.match(/^(Chats|Tasks)$/)", "search results");
  await esc();
  await esc();
  await waitFor("!document.querySelector('#chatFly') && document.activeElement.id === 'chatsDock'", "esc closes flyout");
  if (!wasMini) await ev("document.querySelector('#collapseBtn').click()");
  return `one Chats button; flyout opens, picks ${href}, closes on Esc`;
});

await uc("19 Emoji picker for a project", async () => {
  await go(`#/p/${ctx.pid}/settings`);
  await waitFor("document.querySelector('#projForm .emoji-btn')", "emoji button");
  await ev("document.querySelector('#projForm .emoji-btn').click()");
  await waitFor("document.querySelector('.emoji-menu [data-emoji]')", "emoji grid");
  await shot("19-emoji-picker");
  await ev("document.querySelector('.emoji-menu [data-emoji=\"🚀\"]').click()");
  await waitFor("!document.querySelector('.emoji-menu') && document.querySelector('#projForm .emoji-btn').textContent === '🚀'", "picked");
  await ev("document.querySelector('#projForm').requestSubmit()");
  let p;
  for (let i = 0; i < 30; i++) { p = (await api("/api/projects")).find(x => x.id === ctx.pid); if (p?.emoji === "🚀") break; await sleep(100); }
  check(p?.emoji === "🚀", "emoji not saved " + p?.emoji);
  await go(`#/p/${ctx.pid}/settings`);
  await waitFor("document.querySelector('#projForm .emoji-btn')?.textContent === '🚀'", "settings redrawn");
  await ev("document.querySelector('#projForm .emoji-btn').click()");
  await waitFor("document.querySelector('.emoji-own input')", "own emoji box");
  await type(".emoji-own input", "🧪");
  await ev("document.querySelector('.emoji-own').requestSubmit()");
  await waitFor("document.querySelector('#projForm .emoji-btn').textContent === '🧪'", "typed emoji");
  return "grid pick saved 🚀; typed 🧪 fills the field";
});

await uc("20 Artifact close and full screen", async () => {
  await go(`#/p/${ctx.pid}/artifacts`);
  await waitFor("document.querySelector('#artFull') && document.querySelector('#artDel') && document.querySelector('#artClose')", "artifact buttons");
  check(await ev("document.querySelector('#artDel').title === 'Delete artifact' && document.querySelector('#artClose').title === 'Close'"), "close and delete mixed up");
  await ev("document.querySelector('#artFull').click()");
  await waitFor("document.querySelector('.art-view.art-full') && document.body.classList.contains('art-full-on')", "full screen");
  await shot("20-artifact-full");
  await esc();
  await waitFor("!document.querySelector('.art-full') && !document.body.classList.contains('art-full-on')", "esc leaves full screen");
  const before = (await api(`/api/projects/${ctx.pid}/artifacts`)).length;
  await ev("document.querySelector('#artClose').click()");
  await waitFor(`location.hash.startsWith("#/p/${ctx.pid}/chat")`, "close goes to chat");
  check((await api(`/api/projects/${ctx.pid}/artifacts`)).length === before, "close deleted the artifact");
  return "full screen on and off with Esc; × closes without deleting";
});

await uc("21 Schedule an agent run", async () => {
  await go(`#/p/${ctx.pid}/schedules`);
  await waitFor("document.querySelector('[data-idea]') || document.querySelector('#schedNew')", "schedules page");
  await ev("document.querySelector('#schedNew').click()");
  await waitFor("document.querySelector('#schedForm')", "form");
  await type("#schedForm [name=title]", "Daily check");
  await type("#schedForm [name=prompt]", "List the open bugs.");
  await ev("document.querySelector('#schedForm input[name=repeat][value=weekly]').click()");
  await ev("document.querySelector('#schedForm [name=trial]').click()");
  await waitFor("document.querySelector('#schedForm .day-pick') && !document.querySelector('#schedForm .day-pick').hidden", "day picker");
  const next = await ev("document.querySelector('#schedNext').textContent");
  check(next.startsWith("Next run:"), "preview " + next);
  await shot("21-schedule-form");
  await ev("document.querySelector('#schedForm').requestSubmit()");
  await waitFor("[...document.querySelectorAll('.sched-card b')].some(b => b.textContent === 'Daily check')", "schedule card");
  const sc = (await api(`/api/projects/${ctx.pid}/schedules`)).find(x => x.title === "Daily check");
  check(sc && sc.repeat === "weekly" && sc.next_at && !sc.paused && sc.trial, "saved " + JSON.stringify(sc));
  await ev(`document.querySelector('.sched-card[data-id="${sc.id}"] [data-run]').click()`);
  let last;
  for (let i = 0; i < 80; i++) { last = (await api(`/api/projects/${ctx.pid}/schedules`)).find(x => x.id === sc.id).last; if (last && last.status !== "running") break; await sleep(150); }
  check(last?.status === "ran" && last.session_id, "run " + JSON.stringify(last));
  await go(`#/p/${ctx.pid}/schedules`);
  await waitFor(`document.querySelector('.sched-card[data-id="${sc.id}"] .sched-last.ok')`, "ran shown");
  await ev(`document.querySelector('.sched-card[data-id="${sc.id}"] [data-pause]').click()`);
  let paused;
  for (let i = 0; i < 30; i++) { paused = (await api(`/api/projects/${ctx.pid}/schedules`)).find(x => x.id === sc.id); if (paused.paused) break; await sleep(100); }
  check(paused.paused && !paused.next_at, "pause " + JSON.stringify(paused));
  await go(`#/p/${ctx.pid}/overview`);
  await waitFor("document.querySelector('.ov-meta')", "overview");
  await go(`#/p/${ctx.pid}/schedules`);
  await waitFor(`document.querySelector('.sched-card[data-id="${sc.id}"] [data-del]')`, "card again");
  await ev(`document.querySelector('.sched-card[data-id="${sc.id}"] [data-del]').click()`);
  await waitFor("document.querySelector('.modal-card button.danger')", "confirm delete");
  await ev("document.querySelector('.modal-card button.danger').click()");
  await waitFor(`!document.querySelector('.sched-card[data-id="${sc.id}"]')`, "deleted");
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("document.querySelector('#schedBtn') && document.querySelector('#input')", "chat composer");
  await type("#input", "Summarise today's changes.");
  await ev("document.querySelector('#schedBtn').click()");
  await waitFor("document.querySelector('#schedForm')", "form from chat");
  check(await ev("document.querySelector('#schedForm [name=prompt]').value === \"Summarise today's changes.\""), "prompt not carried over");
  check(!(await ev("document.querySelector('#schedForm .sched-chat')")), "same/new chat choice shown for a chat schedule");
  await type("#schedForm [name=title]", "From chat");
  await ev("document.querySelector('#schedForm').requestSubmit()");
  let fromChat;
  for (let i = 0; i < 30; i++) { fromChat = (await api(`/api/projects/${ctx.pid}/schedules`)).find(x => x.title === "From chat"); if (fromChat) break; await sleep(100); }
  check(fromChat?.session_id === ctx.pmChat && !fromChat.fresh, "chat link " + JSON.stringify(fromChat));
  await fetch(`${base}/api/schedules/${fromChat.id}`, { method: "DELETE", headers: { Origin: base } });
  return `weekly schedule saved, Run now ran in chat ${last.session_id}, paused, deleted; scheduled from a chat into chat ${ctx.pmChat}`;
});

await uc("22 Back up now, restore with a restart, queue and cancel", async () => {
  await go("#/settings");
  await waitFor("document.querySelector('#backupNow')", "data section");
  const before = (await api("/api/backups")).items.length;
  await ev("document.querySelector('#backupNow').click()");
  await waitFor(`document.querySelectorAll('.backup-list li').length === ${before + 1}`, "new backup listed");
  const top = (await api("/api/backups")).items[0];
  check(top.kind === "manual" && top.size > 0, "backup " + JSON.stringify(top));
  const probe = await api("/api/projects", { method: "POST", body: JSON.stringify({ name: "Restore probe" }) });
  check(probe.id, "probe project not made " + JSON.stringify(probe));
  await ev(`document.querySelector('[data-restore="${top.name}"]').click()`);
  await waitFor("document.querySelector('.modal-card button.danger')", "restore confirm");
  await ev("document.querySelector('.modal-card button.danger').click()");
  let restored = false;
  for (let i = 0; i < 100 && !restored; i++) {
    await sleep(200);
    const b = await api("/api/backups").catch(() => null);
    const ps = b && !b.pending_restore ? await api("/api/projects").catch(() => null) : null;
    restored = Array.isArray(ps) && !ps.some(p => p.id === probe.id);
  }
  check(restored, "restart did not restore the backup");
  await waitFor("document.querySelector('#backupNow')", "page back after restart", 15000);
  const queued = await api(`/api/backups/${encodeURIComponent(top.name)}/restore`, { method: "POST" });
  check(queued.pending_restore === top.name, "restore not queued " + JSON.stringify(queued));
  await go("#/floor"); await go("#/settings");
  await waitFor("document.querySelector('.data-pending #restoreRestart')", "restore waiting notice with Restart now");
  await shot("22-data");
  await ev("document.querySelector('#restoreCancel').click()");
  await waitFor("!document.querySelector('.data-pending')", "restore cancelled");
  check((await api("/api/backups")).pending_restore === "", "restore still queued");
  const extra = `${files}/extra`;
  fs.mkdirSync(extra, { recursive: true });
  const set = await api("/api/backups/settings", { method: "PUT", body: JSON.stringify({ copy_to: extra }) });
  check(set.copy_to && set.copy_to.endsWith("/files/extra"), "extra copy not saved " + JSON.stringify(set));
  let copied = false;
  for (let i = 0; i < 40 && !copied; i++) { await sleep(150); copied = fs.existsSync(`${extra}/Khinetic Backups/${top.name}`); }
  check(copied, "backup not copied to the extra folder");
  await go("#/floor"); await go("#/settings");
  await waitFor("document.querySelector('.copy-row.on')", "extra copy shown");
  await ev("document.querySelector('#copyOff').click()");
  await waitFor("document.querySelector('#copyPick') && !document.querySelector('.copy-row.on')", "extra copy turned off");
  return `backup ${top.name} saved; Restore restarted the server and removed a project made after it; queued restore cancelled; extra copy written and turned off`;
});

await uc("22a Restore from a file shows what the copy holds", async () => {
  await go("#/settings");
  await waitFor("document.querySelector('#backupImport')", "Restore from a file button");
  await waitFor("document.querySelector('.data-now')", "current contents line");
  const src = (await api("/api/backups")).items.find(x => x.kind === "manual");
  check(src && src.summary && src.summary.projects.length > 0, "backup has no contents summary " + JSON.stringify(src));
  const file = `${files}/moved-from-other-mac.db`;
  fs.copyFileSync(`${files}/../data/backups/${src.name}`, file);
  const doc = await send("DOM.getDocument", {});
  const q = await send("DOM.querySelector", { nodeId: doc.result.root.nodeId, selector: "#backupFile" });
  await send("DOM.setFileInputFiles", { nodeId: q.result.nodeId, files: [file] });
  await waitFor("!document.querySelector('#modal').hidden && document.querySelector('.modal-card').textContent.includes('This copy:')", "restore confirm with contents", 15000);
  await shot("22a-import-confirm");
  await ev("[...document.querySelectorAll('.modal-card button')].find(b => !b.classList.contains('danger') && /cancel/i.test(b.textContent)).click()");
  await waitFor("document.querySelector('#modal').hidden", "confirm closed");
  const got = (await api("/api/backups")).items.find(x => x.kind === "imported");
  check(got && got.summary && got.summary.chats === src.summary.chats, "imported copy missing " + JSON.stringify(got));
  await waitFor("[...document.querySelectorAll('.backup-list small')].some(s => s.textContent === 'From a file · ' + s.textContent.split(' · ')[1])", "imported copy listed");
  await waitFor("document.querySelector('.bk-has')", "contents shown per copy");
  return `imported ${got.name} through the file picker; confirm showed "This copy" vs "Now"; ${got.summary.projects.length} projects, ${got.summary.chats} chats`;
});

await uc("22b Schedule posts its result as a card; keyboard shortcuts", async () => {
  const x = await api(`/api/projects/${ctx.pid}/schedules`, { method: "POST", body: JSON.stringify({ title: "Morning notes", agent: "pm", prompt: "Summarize the board", repeat: "daily", at: "07:00", post_card: true }) });
  check(x.post_card, "post_card not saved");
  const started = await api(`/api/schedules/${x.id}/run`, { method: "POST" });
  check(started.ok, "run now did not answer with JSON");
  let run = null;
  for (let i = 0; i < 60 && !run; i++) { await sleep(250); const rs = await api(`/api/schedules/${x.id}/runs`); if (rs[0]?.card_id) run = rs[0]; }
  check(run, "no card posted");
  await go(`#/p/${ctx.pid}/schedules`);
  await waitFor(`document.querySelector('[data-run-card="${run.card_id}"]')`, "card link");
  await ev(`document.querySelector('[data-run-card="${run.card_id}"]').click()`);
  await waitFor("document.querySelector('.modal-card h3')?.textContent.includes('Morning notes')", "posted card opens");
  await esc();
  await waitFor("document.querySelector('#modal').hidden", "card closed");
  await ev("document.activeElement.blur()");
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "?", code: "Slash", modifiers: 8, windowsVirtualKeyCode: 191 });
  await waitFor("document.querySelector('.keys-card')", "shortcut sheet");
  await shot("22b-shortcuts");
  await esc();
  await waitFor("document.querySelector('#modal').hidden", "sheet closed");
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "3", code: "Digit3", modifiers: 1, windowsVirtualKeyCode: 51 });
  await waitFor("location.hash.endsWith('/board')", "alt+3 opens board");
  await waitFor(`document.querySelector('.card[data-id="${run.card_id}"] .from-sched')`, "scheduled tag on card");
  await ev("document.querySelector('[data-filter=sched]').click()");
  await waitFor(`[...document.querySelectorAll('.board .card')].every(c => c.querySelector('.from-sched')) && document.querySelector('.card[data-id="${run.card_id}"]')`, "from-schedules filter");
  await ev("document.querySelector('[data-filter=mine]').click()");
  await waitFor(`!document.querySelector('.card[data-id="${run.card_id}"]') && document.querySelector('.board .card')`, "hide-scheduled filter");
  await ev("document.querySelector('[data-filter=all]').click()");
  await api(`/api/schedules/${x.id}`, { method: "DELETE" }).catch(() => {});
  return `card #${run.card_id} posted, tagged and filtered; ? sheet, ⌥3 board`;
});

await uc("24 Main chats only in the list, tasks inside, settings sections fit", async () => {
  const lead = await api(`/api/projects/${ctx.pid}/sessions`, { method: "POST", body: JSON.stringify({ agent: "lead" }) });
  await ev("localStorage.setItem('chatList', 'open')");
  const card = await api(`/api/projects/${ctx.pid}/cards`, { method: "POST", body: JSON.stringify({ title: "Check the logout button" }) });
  await go(`#/p/${ctx.pid}/chat/${lead.id}`);
  await waitFor(`document.querySelector('.sess.on[data-sid="${lead.id}"]')`, "lead chat");
  check(await ev("document.querySelector('#tasksDD').hidden"), "Tasks button shown with no tasks");
  await type("#input", `Please start card #${card.id} now`);
  await enter();
  await waitFor(`document.querySelector('#msgs .task-row[data-card="${card.id}"] .task-st')?.textContent === 'To check'`, "live task row", 15000);
  await waitFor("document.querySelector('#tasksDD summary')?.textContent.includes('Tasks 1')", "Tasks button");
  await waitFor(`document.querySelector('.sess[data-sid="${lead.id}"] .meta')?.textContent.includes('1 needs you')`, "needs you in the list");
  const all = await api(`/api/projects/${ctx.pid}/sessions`);
  const task = all.find(s => s.card_id === card.id);
  check(task.parent_id === lead.id, "parent " + task.parent_id);
  const listed = await ev("[...document.querySelectorAll('#sessionList .sess')].filter(a => a.offsetParent).map(a => +a.dataset.sid)");
  check(all.every(s => listed.includes(s.id) === (s.pinned || !s.card_id)), "list shows " + listed);
  await ev("document.querySelector('#tasksDD summary').click()");
  await sleep(200); await shot("24-tasks");
  await ev("document.querySelector('#tasksDD .task-row').click()");
  await waitFor("document.querySelector('.chat-back')?.textContent.length > 2 && document.querySelector('.chat-head .title').textContent.includes('logout')", "task chat with a back link");
  check(await ev(`document.querySelector('.sess.on')?.dataset.sid === '${lead.id}'`), "main chat not highlighted");
  check(!(await ev("document.querySelector('.sess-tasks').offsetParent")), "tasks visible in the list");
  await shot("24-task-chat");
  await ev("const q = document.querySelector('#sessSearch'); q.value = 'logout'; q.dispatchEvent(new Event('input'))");
  await waitFor(`document.querySelector('.sess-tasks .sess[data-sid="${task.id}"]')?.offsetParent`, "task found by search");
  await ev("const q2 = document.querySelector('#sessSearch'); q2.value = ''; q2.dispatchEvent(new Event('input'))");
  check(!(await ev("document.querySelector('.sess-tasks').offsetParent")), "tasks stay after search");
  await ev("document.querySelector('.chat-back').click()");
  await waitFor(`location.hash.endsWith('/chat/${lead.id}')`, "back to the main chat");
  await api("/api/api-key", { method: "PUT", body: JSON.stringify({ key: "sk-ant-api03-" + "x".repeat(80) }) });
  for (const panel of ["appearance", "reminders", "claude", "backups", "about"]) {
    await go(`#/settings/${panel}`);
    await waitFor(`document.querySelector('.set-nav a.on')?.dataset.panel === '${panel}' && document.querySelector('.set-page:not([hidden]) .set-row')`, panel);
    const bad = await ev("[...document.querySelectorAll('.set-page:not([hidden]) .set-row > span:first-child')].filter(s => s.offsetParent && s.offsetWidth < 150).length");
    check(bad === 0, `${panel}: ${bad} squeezed labels`);
  }
  await go("#/settings/claude");
  await waitFor("document.querySelector('[name=keyMode][value=always]')", "key modes");
  await ev("document.querySelector('[name=keyMode][value=always]').click()");
  await waitFor("fetch('/api/api-key').then(r => r.json()).then(k => k.mode === 'always')", "mode saved");
  await ev("document.querySelector('#keyRemove').click()");
  await waitFor("fetch('/api/api-key').then(r => r.json()).then(k => !k.set)", "key removed");
  return `task #${card.id} shown live in chat ${lead.id}, hidden from the list; 5 settings sections`;
});

await uc("26 Repeat runs of a card share one row, home and overview show main chats", async () => {
  const all = await api(`/api/projects/${ctx.pid}/sessions`);
  const first = all.find(s => s.title.includes("logout") && s.parent_id);
  const lead = first.parent_id;
  await go(`#/p/${ctx.pid}/chat/${lead}`);
  await waitFor("document.querySelector('#tasksDD summary')?.textContent.includes('Tasks 1')", "one task");
  check(!(await ev("!!document.querySelector('#tasksDD .task-more')")), "other runs offered after a single run");
  await type("#input", `Please start card #${first.card_id} again`);
  await enter();
  await waitFor("document.querySelector('#tasksDD .task-more')?.textContent === 'Show 1 other run'", "other run offered", 15000);
  await waitFor(`fetch('/api/projects/${ctx.pid}/sessions').then(r => r.json()).then(l => l.every(s => !s.running))`, "runs finished", 15000);
  await sleep(600);
  check(await ev("document.querySelector('#tasksDD summary').textContent.includes('Tasks 1')"), "counted twice");
  await ev("document.querySelector('#tasksDD summary').click()");
  await ev("document.querySelector('#tasksDD .task-more').click()");
  check(await ev("document.querySelector('#tasksDD details').open"), "menu closed");
  const rows = await ev("[...document.querySelectorAll('#tasksDD .task-row')].map(a => +a.href.split('/').pop())");
  const runs = (await api(`/api/projects/${ctx.pid}/sessions`)).filter(s => s.card_id === first.card_id);
  check(rows.length === 2 && rows[0] === Math.max(...runs.map(s => s.id)) && rows[1] === first.id, "rows " + rows);
  await sleep(200); await shot("26-runs");
  const tasks = (await api(`/api/projects/${ctx.pid}/sessions`)).filter(s => s.card_id && !s.pinned).map(s => s.id);
  await go("#/");
  await waitFor(`document.querySelector('#homeNow .resume[data-sid="${lead}"]')`, "main chat on home");
  const home = await ev("[...document.querySelectorAll('#homeNow .resume')].map(a => +a.dataset.sid)");
  check(!home.some(id => tasks.includes(id)), "task chat on home " + home);
  await shot("26-home");
  await go(`#/p/${ctx.pid}/overview`);
  await waitFor(`document.querySelector('.ov-list a.rc[href$="/chat/${lead}"]')`, "main chat on overview");
  const ov = await ev("[...document.querySelectorAll('.ov-list a.rc')].map(a => +a.href.split('/').pop())");
  check(!ov.some(id => tasks.includes(id)), "task chat on overview " + ov);
  return `2 runs in one row; home ${home.length} and overview ${ov.length} main chats`;
});

await uc("25 Update notice links to what's new", async () => {
  await go("#/floor");
  const mini = await ev("document.body.classList.contains('side-mini')");
  await ev("document.body.classList.remove('side-mini')");
  for (const s of ["countdown", "ready"]) {
    await ev(`window.khUpdate({ state: "${s}", version: "9.9.9", seconds: 10 })`);
    check(await ev("document.querySelector('#updateBox a')?.href.endsWith('/releases/tag/v9.9.9') && document.querySelector('#updateBox a').offsetParent !== null"), `no link while ${s}`);
    check(await ev("!!document.querySelector('#updateBox [data-up=now]')"), `no restart button while ${s}`);
  }
  await sleep(400); await shot("25-update");
  await ev("window.khUpdate({ state: 'idle' })");
  check(await ev("document.querySelector('#updateBox').hidden"), "notice stays");
  await ev(`document.body.classList.toggle('side-mini', ${mini})`);
  return "link shown during the countdown and when ready";
});

await uc("23 Delete the project", async () => {
  await go(`#/p/${ctx.pid}/settings`);
  await ev("document.querySelector('#delProj').click()");
  await waitFor("document.querySelector('.modal-card button.danger')", "confirm");
  await ev("document.querySelector('.modal-card button.danger').click()");
  await waitFor("location.hash === '#/floor'", "back to floor");
  check(!(await ev("document.querySelector('#projectList').textContent.includes('Shop')")), "still in sidebar");
  await go(`#/p/${ctx.pid}/chat/${ctx.pmChat}`);
  await waitFor("location.hash === '#/floor'", "stale link redirect");
  return `removed; old link → floor with "${(await toasts()).split(" | ").pop()}"`;
});

fs.writeFileSync(`${out}/results.json`, JSON.stringify({ results, ctx }, null, 1));
for (const r of results) console.log(`${r.ok ? "PASS" : "FAIL"}  ${r.name}  (${r.s}s)  ${r.note}`);
ws.close();
process.exitCode = results.every(r => r.ok) ? 0 : 1;
