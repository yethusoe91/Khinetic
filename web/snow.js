(() => {
  const root = document.documentElement;
  const LEDGES = "#homeNeeds, #homeNow, #pad";
  const COL = 3, INSET = 18, MAX_H = 11, GROUND_H = 22, GROUND_GAIN = 4, SWEEP = 4, GRAB = 6, GRAVITY = 1500, MAX_THROW = 2400;
  let armed = false, cv = null, ctx = null, raf = 0, last = 0;
  let w = 0, h = 0, left = 0, clock = 0, sinceScan = 1;
  let flakes = [], bits = [], piles = [], ground = null, ball = null, drag = null, hover = null;

  const available = () => root.dataset.season === "xmas";
  const wanted = () => {
    if (!available()) return false;
    let v = null;
    try { v = localStorage.getItem("snow"); } catch {}
    return v === "on";
  };
  const rand = (a, b) => a + Math.random() * (b - a);

  const newFlake = (anywhere) => ({
    x: rand(left, w), y: anywhere ? rand(0, h) : -4, r: rand(0.6, 1.7),
    vy: rand(16, 46), vx: rand(-6, 6), sway: rand(4, 12), ph: rand(0, 6.3), a: rand(0.45, 1),
  });

  function resize() {
    const dpr = Math.min(2, devicePixelRatio || 1);
    w = innerWidth; h = innerHeight;
    cv.width = Math.round(w * dpr); cv.height = Math.round(h * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    left = Math.max(0, document.getElementById("main")?.getBoundingClientRect().left || 0);
    const want = Math.min(320, Math.round((w - left) * h / 4500));
    while (flakes.length < want) flakes.push(newFlake(true));
    flakes.length = want;
  }

  const newPile = (el) => ({ el, hs: new Float32Array(0), x0: 0, top: 0, span: 0, box: null, fresh: true });
  const cap = (p) => p.el ? MAX_H : GROUND_H;

  function scan() {
    const els = [...document.querySelectorAll(LEDGES)];
    piles = els.map(el => piles.find(p => p.el === el) || newPile(el));
    piles.push(ground);
  }

  function measure() {
    for (const p of piles) {
      const b = p.el ? p.el.getBoundingClientRect() : { left, right: w, top: h, bottom: h + 1, width: w - left, height: 1 };
      const inset = p.el ? INSET : 0;
      p.box = b;
      p.top = b.top;
      p.x0 = b.left + inset;
      p.span = Math.max(0, b.width - inset * 2);
      p.live = p.span > 30 && b.height > 0 && (!p.el || (b.top > 4 && b.top < h));
      const n = Math.floor(p.span / COL);
      if (n === p.hs.length) continue;
      const old = p.hs;
      p.hs = new Float32Array(n);
      for (let i = 0; i < n; i++) p.hs[i] = old.length ? old[Math.min(old.length - 1, Math.floor(i * old.length / n))] : 0;
      if (p.fresh && p.el) drift(p);
      p.fresh = false;
    }
  }

  function drift(p) {
    let v = rand(2, 5);
    for (let i = 0; i < p.hs.length; i++) {
      v = Math.max(1, Math.min(7, v + rand(-0.5, 0.5)));
      p.hs[i] = v;
    }
  }

  const edge = (p, i) => p.el ? Math.min(1, Math.min(i, p.hs.length - 1 - i) / 6) : 1;
  const colAt = (p, x) => Math.floor((x - p.x0) / COL);
  const inside = (b, x, y) => x > b.left && x < b.right && y > b.top && y < b.bottom;

  function surfaceAt(x, y) {
    for (const p of piles) {
      if (!p.live || y > p.top + 5) continue;
      const mid = colAt(p, x);
      for (let i = Math.max(0, mid - GRAB); i <= Math.min(p.hs.length - 1, mid + GRAB); i++) {
        const height = p.hs[i] * edge(p, i);
        if (height > 1.2 && y >= p.top - height - 7) return p;
      }
    }
    return null;
  }

  function brushAt(x, y) {
    for (const p of piles) {
      if (!p.live || y > p.top + 6) continue;
      const mid = colAt(p, x);
      let taken = 0;
      for (let i = Math.max(0, mid - SWEEP); i <= Math.min(p.hs.length - 1, mid + SWEEP); i++) {
        const height = p.hs[i] * edge(p, i);
        if (height < 0.3 || y < p.top - height - 4) continue;
        const cut = p.hs[i] * (1 - Math.abs(i - mid) / (SWEEP + 1));
        p.hs[i] -= cut;
        taken += cut;
      }
      if (taken > 0.5) puff(x, Math.min(y, p.top - 1), Math.min(7, Math.ceil(taken / 5)), 150, true);
    }
  }

  function brush(x, y) {
    const from = hover || { x, y }, steps = Math.min(40, Math.max(1, Math.ceil(Math.hypot(x - from.x, y - from.y) / 5)));
    for (let s = 1; s <= steps; s++) brushAt(from.x + (x - from.x) * s / steps, from.y + (y - from.y) * s / steps);
    hover = { x, y };
  }

  function scoop(x, y) {
    if (!ball) return;
    for (const p of piles) {
      if (!p.live || Math.abs(y - p.top) > 24) continue;
      const reach = Math.ceil((ball.r + 5) / COL), mid = colAt(p, x);
      for (let i = Math.max(0, mid - reach); i <= Math.min(p.hs.length - 1, mid + reach); i++) {
        ball.mass += p.hs[i] * COL;
        p.hs[i] = 0;
      }
    }
    ball.r = Math.min(24, 4 + Math.sqrt(ball.mass) * 0.45);
  }

  function puff(x, y, n, power, up) {
    for (let i = 0; i < n; i++) {
      const a = up ? rand(-Math.PI * 0.95, -Math.PI * 0.05) : rand(0, Math.PI * 2), s = rand(0.25, 1) * power;
      bits.push({ x, y, vx: Math.cos(a) * s, vy: Math.sin(a) * s, r: rand(0.8, 2.4), life: rand(0.35, 0.8), age: 0 });
    }
  }

  function land(p, x) {
    const mid = colAt(p, x), sigma = Math.max(3, ball.r * 1.1 / COL), reach = Math.ceil(sigma * 3);
    let total = 0;
    for (let d = -reach; d <= reach; d++) total += Math.exp(-(d * d) / (2 * sigma * sigma));
    for (let d = -reach; d <= reach; d++) {
      const i = mid + d;
      if (i < 0 || i >= p.hs.length) continue;
      p.hs[i] = Math.min(cap(p) + 5, p.hs[i] + ball.mass / COL * Math.exp(-(d * d) / (2 * sigma * sigma)) / total);
    }
    puff(x, p.top - 2, 8 + Math.round(ball.r), 260, true);
    ball = null;
  }

  function burst(x, y) {
    puff(x, y, 10 + Math.round(ball.r * 1.2), 320, false);
    ball = null;
  }

  function flyBall(dt) {
    const py = ball.y;
    ball.vy += GRAVITY * dt;
    ball.x += ball.vx * dt;
    ball.y += ball.vy * dt;
    for (const p of piles) {
      if (!p.live) continue;
      const b = p.box, over = ball.x > b.left && ball.x < b.right;
      if (over && ball.vy > 0 && py + ball.r <= b.top + 2 && ball.y + ball.r >= b.top) return land(p, ball.x);
    }
    if (ball.x < left + ball.r) return burst(left + 2, ball.y);
    if (ball.x > w - ball.r) return burst(w - 2, ball.y);
    if (ball.y > h - ball.r) return burst(ball.x, h - 2);
  }

  function step(dt) {
    clock += dt;
    sinceScan += dt;
    if (sinceScan > 0.5) { sinceScan = 0; scan(); }
    measure();
    for (const f of flakes) {
      const py = f.y;
      f.y += f.vy * dt;
      f.x += (f.vx + Math.sin(clock * 0.9 + f.ph) * f.sway) * dt;
      let gone = f.y > h + 4 || f.x < left - 6 || f.x > w + 6;
      for (const p of piles) {
        if (gone || !p.live) continue;
        const i = colAt(p, f.x);
        if (i < 0 || i >= p.hs.length) continue;
        const top = p.top - p.hs[i] * edge(p, i);
        if (py <= top && f.y >= top) {
          const gain = p.el ? 1 : GROUND_GAIN;
          for (let d = -2; d <= 2; d++) {
            const k = i + d;
            if (k >= 0 && k < p.hs.length) p.hs[k] = Math.min(cap(p), p.hs[k] + (d ? 0.12 : 0.22) * f.r * gain);
          }
          gone = true;
        }
      }
      if (gone) Object.assign(f, newFlake(false));
    }
    for (const p of piles) {
      const a = p.hs, k = Math.min(1, dt * 1.5);
      for (let i = 1; i < a.length - 1; i++) a[i] += ((a[i - 1] + a[i + 1]) / 2 - a[i]) * k;
    }
    if (ball?.held) {
      const k = Math.min(1, dt * 28);
      ball.x += (drag.x - ball.x) * k;
      ball.y += (drag.y - ball.y) * k;
    } else if (ball) flyBall(dt);
    for (const b of bits) {
      b.age += dt;
      b.vy += GRAVITY * 0.6 * dt;
      b.x += b.vx * dt;
      b.y += b.vy * dt;
    }
    bits = bits.filter(b => b.age < b.life);
  }

  function draw() {
    const dark = root.dataset.scheme !== "light";
    const flake = dark ? "#fff" : "#8fa6bd", rim = dark ? "" : "rgba(84, 108, 134, .5)";
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = flake;
    for (const f of flakes) {
      if (piles.some(p => p.live && inside(p.box, f.x, f.y))) continue;
      ctx.globalAlpha = f.a;
      ctx.beginPath();
      ctx.arc(f.x, f.y, f.r, 0, 6.3);
      ctx.fill();
    }
    ctx.globalAlpha = 1;
    ctx.fillStyle = dark ? "#fff" : "#eef3f9";
    ctx.strokeStyle = rim;
    ctx.lineWidth = 1;
    for (const p of piles) {
      if (!p.live || !p.hs.length) continue;
      ctx.beginPath();
      ctx.moveTo(p.x0, p.top + 0.5);
      if (!p.el) ctx.lineTo(p.x0, p.top + 0.5 - p.hs[0]);
      for (let i = 0; i < p.hs.length; i++) ctx.lineTo(p.x0 + (i + 0.5) * COL, p.top + 0.5 - p.hs[i] * edge(p, i));
      if (!p.el) ctx.lineTo(p.x0 + p.hs.length * COL, p.top + 0.5 - p.hs[p.hs.length - 1]);
      ctx.lineTo(p.x0 + p.hs.length * COL, p.top + 0.5);
      ctx.closePath();
      ctx.fill();
      if (rim) ctx.stroke();
    }
    for (const b of bits) {
      ctx.globalAlpha = 1 - b.age / b.life;
      ctx.beginPath();
      ctx.arc(b.x, b.y, b.r, 0, 6.3);
      ctx.fill();
      if (rim) ctx.stroke();
    }
    ctx.globalAlpha = 1;
    if (!ball) return;
    ctx.beginPath();
    ctx.arc(ball.x, ball.y, ball.r, 0, 6.3);
    ctx.fill();
    if (rim) ctx.stroke();
    ctx.save();
    ctx.clip();
    ctx.fillStyle = "#c9d6e4";
    ctx.fill();
    ctx.fillStyle = "#fff";
    ctx.beginPath();
    ctx.arc(ball.x - ball.r * 0.18, ball.y - ball.r * 0.2, ball.r * 0.95, 0, 6.3);
    ctx.fill();
    ctx.restore();
  }

  function frame(t) {
    raf = requestAnimationFrame(frame);
    const dt = Math.min(0.05, (t - last) / 1000 || 0);
    last = t;
    step(dt);
    draw();
  }

  function onDown(e) {
    if (e.button !== 0 || e.pointerType === "touch" || drag || !surfaceAt(e.clientX, e.clientY)) return;
    e.preventDefault();
    drag = { x: e.clientX, y: e.clientY, id: e.pointerId, trail: [] };
    hover = null;
    ball = { x: e.clientX, y: e.clientY, vx: 0, vy: 0, r: 4, mass: 0, held: true };
    root.classList.remove("snow-grab");
    root.classList.add("snow-grabbing");
    scoop(e.clientX, e.clientY);
  }

  function onMove(e) {
    if (!drag) {
      if (e.pointerType === "touch") return;
      brush(e.clientX, e.clientY);
      return root.classList.toggle("snow-grab", !!surfaceAt(e.clientX, e.clientY));
    }
    if (e.pointerId !== drag.id) return;
    drag.x = e.clientX; drag.y = e.clientY;
    drag.trail.push({ x: e.clientX, y: e.clientY, t: performance.now() });
    if (drag.trail.length > 8) drag.trail.shift();
    scoop(e.clientX, e.clientY);
  }

  function onUp(e) {
    if (!drag || e.pointerId !== drag.id) return;
    const now = performance.now(), trail = drag.trail.filter(s => now - s.t < 90);
    drag = null;
    root.classList.remove("snow-grabbing");
    const eat = ev => { ev.stopPropagation(); ev.preventDefault(); };
    addEventListener("click", eat, true);
    setTimeout(() => removeEventListener("click", eat, true), 0);
    if (!ball) return;
    ball.held = false;
    if (trail.length > 1) {
      const a = trail[0], b = trail[trail.length - 1], span = Math.max(16, b.t - a.t) / 1000;
      ball.vx = (b.x - a.x) / span;
      ball.vy = (b.y - a.y) / span;
      const speed = Math.hypot(ball.vx, ball.vy);
      if (speed > MAX_THROW) { ball.vx *= MAX_THROW / speed; ball.vy *= MAX_THROW / speed; }
    }
  }

  function run() {
    if (cv) return;
    cv = document.createElement("canvas");
    cv.id = "snow";
    cv.setAttribute("aria-hidden", "true");
    document.body.append(cv);
    ctx = cv.getContext("2d");
    flakes = []; bits = []; piles = []; ground = newPile(null); ball = null; drag = null; hover = null; sinceScan = 1;
    resize();
    addEventListener("resize", resize);
    addEventListener("pointerdown", onDown, true);
    addEventListener("pointermove", onMove, true);
    addEventListener("pointerup", onUp, true);
    addEventListener("pointercancel", onUp, true);
    last = performance.now();
    raf = requestAnimationFrame(frame);
  }

  function halt() {
    if (!cv) return;
    cancelAnimationFrame(raf);
    removeEventListener("resize", resize);
    removeEventListener("pointerdown", onDown, true);
    removeEventListener("pointermove", onMove, true);
    removeEventListener("pointerup", onUp, true);
    removeEventListener("pointercancel", onUp, true);
    root.classList.remove("snow-grab", "snow-grabbing");
    cv.remove();
    cv = ctx = ball = drag = null;
  }

  const sync = () => armed && wanted() ? run() : halt();

  window.snow = {
    available,
    on: wanted,
    start() { armed = true; sync(); },
    stop() { armed = false; sync(); },
    set(v) {
      try { localStorage.setItem("snow", v ? "on" : "off"); } catch {}
      sync();
    },
  };
})();
