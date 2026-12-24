/* 王城之下 · 顶视角大地图（canvas 透视投影，可拖拽 / 缩放 / 点选） */
(function () {
  'use strict';
  const WC = window.WC, S = WC.S;
  const D = 700;                       // 投影距离
  const TILT = 1.0;                    // 固定顶视角的垂直压缩系数
  const FONT = '"STKaiti","KaiTi","楷体","Kaiti SC","Songti SC","SimSun",serif';
  const CW = [0, 30, 38, 48], CH = [0, 26, 34, 44];
  const SEA = '#7fa3b5', INK = '#4a3d2c';
  const M = (WC.Map = { canvas: null, ctx: null, W: 0, H: 0, dpr: 1, cx: 1210, cy: 1000, zoom: 0.6, minZoom: 0.2, dirty: true, tween: null, pts: new Map(), pinch: null, moved: false, mounts: [], banner: '', tilt: TILT });

  const clamp = (v, a, b) => (v < a ? a : v > b ? b : v);
  function proj(x, y, z) {
    const sc = (M.zoom * D) / Math.max(40, D + (M.cy - y));
    return { x: M.W / 2 + (x - M.cx) * sc, y: M.H / 2 + (y - M.cy) * sc * M.tilt - (z || 0) * sc, s: sc };
  }
  function unproj(sx, sy) {
    const u = (sy - M.H / 2) / (M.tilt * M.zoom * D);
    if (u <= -0.97) return null;
    const t = (u * D) / (1 + u), sc = (M.zoom * D) / (D - t);
    return { x: M.cx + (sx - M.W / 2) / sc, y: M.cy + t, s: sc };
  }
  function clampCam() { M.cx = clamp(M.cx, 0, S.map.world.w); M.cy = clamp(M.cy, -150, S.map.world.h + 150); }
  function mulberry32(a) {
    return function () { a |= 0; a = (a + 0x6d2b79f5) | 0; let t = Math.imul(a ^ (a >>> 15), 1 | a); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
  }

  function buildMounts() {
    const rnd = mulberry32(20241), out = [];
    const near = (x, y) => S.map.cities.some((c) => Math.hypot(c.x - x, c.y - y) < 36);
    for (const r of S.map.mountains) {
      for (let i = 0; i < r.length - 1; i++) {
        const a = r[i], b = r[i + 1], len = Math.hypot(b[0] - a[0], b[1] - a[1]), n = Math.max(1, Math.round(len / 46));
        for (let k = 0; k <= n; k++) {
          if (k === n && i < r.length - 2) continue;
          const t = k / n, x = a[0] + (b[0] - a[0]) * t + (rnd() - 0.5) * 26, y = a[1] + (b[1] - a[1]) * t + (rnd() - 0.5) * 26;
          if (!near(x, y)) out.push({ x, y, w: 52 + rnd() * 40, h: 34 + rnd() * 34 });
        }
      }
    }
    M.mounts = out;
  }

  /* —— 绘制 —— */
  function path(pts, close) {
    const ctx = M.ctx;
    ctx.beginPath();
    pts.forEach((p, i) => (i ? ctx.lineTo(p.x, p.y) : ctx.moveTo(p.x, p.y)));
    if (close) ctx.closePath();
  }
  function drawGround() {
    const ctx = M.ctx, W = M.W, H = M.H, map = S.map;
    const g = ctx.createRadialGradient(W / 2, H / 2, Math.min(W, H) * 0.2, W / 2, H / 2, Math.max(W, H) * 0.85);
    g.addColorStop(0, '#f0e4c8'); g.addColorStop(1, '#d9c79e');
    ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
    // 海域
    const sea = [[2330, -900]].concat(map.coast, [[740, 2800], [3400, 2800], [3400, -900]]).map((p) => proj(p[0], p[1], 0));
    path(sea, true); ctx.fillStyle = SEA; ctx.fill();
    const bo = [];
    for (let i = 0; i < 40; i++) { const a = (i / 40) * Math.PI * 2; bo.push(proj(map.bohai[0] + Math.cos(a) * map.bohai[2], map.bohai[1] + Math.sin(a) * map.bohai[3], 0)); }
    path(bo, true); ctx.fill();
    ctx.strokeStyle = 'rgba(255,255,255,.55)'; ctx.lineWidth = 2.2; path(map.coast.map((p) => proj(p[0], p[1], 0))); ctx.stroke();
    ctx.strokeStyle = 'rgba(70,100,120,.35)'; ctx.lineWidth = 1; path(bo, true); ctx.stroke();
    // 波纹
    ctx.strokeStyle = 'rgba(255,255,255,.5)'; ctx.lineWidth = 1.2;
    for (const w of WAVES) { const p = proj(w[0], w[1], 0); if (p.s < 0.12) continue; const r = 16 * p.s; ctx.beginPath(); ctx.moveTo(p.x - r, p.y); ctx.quadraticCurveTo(p.x - r / 2, p.y - r * 0.45, p.x, p.y); ctx.quadraticCurveTo(p.x + r / 2, p.y + r * 0.45, p.x + r, p.y); ctx.stroke(); }
    // 河流
    ctx.lineCap = 'round'; ctx.lineJoin = 'round';
    for (const r of map.rivers) {
      const pts = r.points.map((p) => proj(p[0], p[1], 0));
      for (let i = 0; i < pts.length - 1; i++) {
        const a = pts[i], b = pts[i + 1];
        ctx.strokeStyle = '#5f8ba6'; ctx.lineWidth = Math.max(1.2, r.width * 0.85 * Math.min((a.s + b.s) / 2, M.zoom * 1.6));
        ctx.beginPath(); ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke();
      }
      const m = pts[Math.floor(pts.length / 2)], fs = clamp(13 * m.s, 0, 13);
      if (fs >= 8) { ctx.font = fs + 'px ' + FONT; ctx.fillStyle = '#3b6a86'; ctx.textAlign = 'center'; ctx.textBaseline = 'bottom'; ctx.fillText(r.name, m.x, m.y - 2); }
    }
    // 州名
    ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
    for (const r of map.regions) {
      const p = proj(r.x, r.y, 0), fs = clamp(54 * p.s, 0, 60);
      if (fs < 13) continue;
      ctx.font = 'bold ' + fs + 'px ' + FONT; ctx.fillStyle = 'rgba(120,86,44,.26)'; ctx.fillText(r.name, p.x, p.y);
    }
  }
  function drawEdges() {
    const ctx = M.ctx;
    for (const e of S.map.edges) {
      const a = S.cityById[e.a], b = S.cityById[e.b];
      const pa = proj(a.x, a.y, 0), pb = proj(b.x, b.y, 0);
      if ((pa.x < -50 && pb.x < -50) || (pa.x > M.W + 50 && pb.x > M.W + 50) || (pa.y < -50 && pb.y < -50) || (pa.y > M.H + 50 && pb.y > M.H + 50)) continue;
      const sc = Math.min((pa.s + pb.s) / 2, M.zoom * 1.6), oa = S.cityState[e.a], ob = S.cityState[e.b];
      const hot = e.a === S.selCity || e.b === S.selCity;
      let col = 'rgba(110,84,52,.8)';
      if (oa && ob && oa.owner && oa.owner === ob.owner) { const p = WC.player(oa.owner); if (p) col = p.color + 'aa'; }
      if (hot) { ctx.strokeStyle = 'rgba(201,162,75,.75)'; ctx.lineWidth = Math.max(4, 10 * sc); ctx.beginPath(); ctx.moveTo(pa.x, pa.y); ctx.lineTo(pb.x, pb.y); ctx.stroke(); }
      ctx.lineCap = 'round';
      ctx.strokeStyle = col; ctx.lineWidth = Math.max(1.4, 5 * sc); ctx.beginPath(); ctx.moveTo(pa.x, pa.y); ctx.lineTo(pb.x, pb.y); ctx.stroke();
      ctx.strokeStyle = 'rgba(243,232,207,.75)'; ctx.lineWidth = Math.max(0.8, 2.6 * sc);
      ctx.setLineDash([Math.max(1.5, 4 * sc), Math.max(2, 5 * sc)]); ctx.beginPath(); ctx.moveTo(pa.x, pa.y); ctx.lineTo(pb.x, pb.y); ctx.stroke(); ctx.setLineDash([]);
    }
  }
  function drawMount(m) {
    const ctx = M.ctx, p = proj(m.x, m.y, 0), s = p.s, w = m.w * s, h = m.h * s;
    if (p.x < -90 || p.x > M.W + 90 || p.y < -20 || p.y > M.H + 130 || s < 0.1) return;
    ctx.lineWidth = Math.max(0.5, 1.1 * s); ctx.strokeStyle = 'rgba(60,48,32,.6)';
    ctx.fillStyle = '#c2b491'; ctx.beginPath(); ctx.moveTo(p.x - w / 2, p.y); ctx.lineTo(p.x - w * 0.06, p.y - h); ctx.lineTo(p.x + w * 0.12, p.y); ctx.closePath(); ctx.fill(); ctx.stroke();
    ctx.fillStyle = '#94866a'; ctx.beginPath(); ctx.moveTo(p.x + w * 0.12, p.y); ctx.lineTo(p.x - w * 0.06, p.y - h); ctx.lineTo(p.x + w / 2, p.y); ctx.closePath(); ctx.fill(); ctx.stroke();
  }
  function drawRoof(cx, by, w, h, col) {
    const ctx = M.ctx, bw = w * 0.7, bh = h * 0.42, ry = by - bh;
    ctx.fillStyle = '#efe4c8'; ctx.fillRect(cx - bw / 2, ry, bw, bh); ctx.strokeRect(cx - bw / 2, ry, bw, bh);
    ctx.fillStyle = col; ctx.beginPath();
    ctx.moveTo(cx - w * 0.64, ry + h * 0.04);
    ctx.quadraticCurveTo(cx - w * 0.4, ry - h * 0.12, cx - w * 0.27, ry - h * 0.6);
    ctx.lineTo(cx + w * 0.27, ry - h * 0.6);
    ctx.quadraticCurveTo(cx + w * 0.4, ry - h * 0.12, cx + w * 0.64, ry + h * 0.04);
    ctx.closePath(); ctx.fill(); ctx.stroke();
    return ry - h * 0.6;
  }
  function drawCity(c, now) {
    const ctx = M.ctx, cd = S.cityState[c.id] || { owner: 0 }, pl = WC.player(cd.owner);
    const col = pl ? pl.color : '#8d8372';
    const p = proj(c.x, c.y, 0), s = p.s;
    if (p.x < -70 || p.x > M.W + 70 || p.y < -20 || p.y > M.H + 130) return;
    const w = CW[c.tier] * s, hh = CH[c.tier] * s, wallH = hh * 0.5, roofH = hh * 0.6, x0 = p.x - w / 2, yt = p.y - wallH;
    ctx.fillStyle = 'rgba(60,45,25,.28)'; ctx.beginPath(); ctx.ellipse(p.x, p.y + 1, w * 0.64, Math.max(1.5, w * 0.2), 0, 0, 6.2832); ctx.fill();
    if (S.selCity === c.id) {
      const k = 0.5 + 0.5 * Math.sin(now / 260);
      ctx.strokeStyle = 'rgba(201,162,75,' + (0.65 + 0.35 * k) + ')'; ctx.lineWidth = 2.5;
      ctx.beginPath(); ctx.ellipse(p.x, p.y, w * 0.9 + k * 3, w * 0.36 + k * 1.5, 0, 0, 6.2832); ctx.stroke();
    }
    ctx.strokeStyle = INK; ctx.lineWidth = Math.max(0.7, 1.1 * s); ctx.fillStyle = '#dccfae';
    ctx.fillRect(x0, yt, w, wallH); ctx.strokeRect(x0, yt, w, wallH);
    const n = c.tier + 3, cw = w / (n * 2 - 1);
    for (let i = 0; i < n; i++) { ctx.fillRect(x0 + i * 2 * cw, yt - cw * 0.9, cw, cw * 0.9); ctx.strokeRect(x0 + i * 2 * cw, yt - cw * 0.9, cw, cw * 0.9); }
    const gw = w * 0.24, gh = wallH * 0.66;
    ctx.fillStyle = '#3a2f24'; ctx.beginPath(); ctx.moveTo(p.x - gw / 2, p.y); ctx.lineTo(p.x - gw / 2, p.y - gh * 0.6); ctx.quadraticCurveTo(p.x, p.y - gh * 1.2, p.x + gw / 2, p.y - gh * 0.6); ctx.lineTo(p.x + gw / 2, p.y); ctx.closePath(); ctx.fill();
    let top = drawRoof(p.x, yt - cw * 0.9, w * 0.8, roofH, col);
    if (c.tier === 2) top = drawRoof(p.x, yt - cw * 0.9 - roofH * 0.62, w * 0.46, roofH * 0.78, col);
    else if (c.tier >= 3) top = drawRoof(p.x, yt - cw * 0.9 - roofH * 0.62, w * 0.54, roofH * 0.85, col);
    // 旗
    const ph = 17 * s, fw = 13 * s, fh = 8 * s, wv = Math.sin(now / 280 + c.id) * 1.8 * s;
    ctx.strokeStyle = INK; ctx.lineWidth = Math.max(0.8, 1.2 * s); ctx.beginPath(); ctx.moveTo(p.x, top); ctx.lineTo(p.x, top - ph); ctx.stroke();
    ctx.fillStyle = col; ctx.beginPath(); ctx.moveTo(p.x, top - ph); ctx.quadraticCurveTo(p.x + fw * 0.5, top - ph + wv, p.x + fw, top - ph + fh * 0.2); ctx.lineTo(p.x, top - ph + fh); ctx.closePath(); ctx.fill(); ctx.stroke();
  }
  function drawLabels() {
    const ctx = M.ctx;
    ctx.textAlign = 'center'; ctx.textBaseline = 'top'; ctx.lineJoin = 'round';
    for (const c of S.map.cities) {
      const p = proj(c.x, c.y, 0), cd = S.cityState[c.id];
      if (p.x < -40 || p.x > M.W + 40 || p.y < -10 || p.y > M.H + 40 || !cd) continue;
      const fs = clamp(17 * p.s, 9.5, 17), sel = S.selCity === c.id;
      ctx.font = (sel ? 'bold ' : '') + fs + 'px ' + FONT;
      const y = p.y + Math.max(2, 4 * p.s);
      ctx.lineWidth = 3; ctx.strokeStyle = 'rgba(243,232,207,.92)'; ctx.strokeText(c.name, p.x, y);
      ctx.fillStyle = sel ? '#8f2a20' : '#2b2622'; ctx.fillText(c.name, p.x, y);
      if (cd.owner && p.s > 0.4) {
        const pl = WC.player(cd.owner), t = clamp(12 * p.s, 9, 12);
        ctx.font = t + 'px ' + FONT; ctx.lineWidth = 2.5;
        const txt = (cd.owner === S.state.me.id ? '我 ' : '') + WC.fmt(cd.troops);
        ctx.strokeText(txt, p.x, y + fs + 1); ctx.fillStyle = pl ? pl.color : '#555'; ctx.fillText(txt, p.x, y + fs + 1);
      }
    }
  }
  function marchPos(m) {
    const a = S.cityById[m.from], b = S.cityById[m.to];
    const k = clamp((WC.now() / 1000 - m.start) / Math.max(1, m.arrive - m.start), 0, 1);
    return { a, b, k, x: a.x + (b.x - a.x) * k, y: a.y + (b.y - a.y) * k };
  }
  function drawMarchPath(m) {
    const ctx = M.ctx, q = marchPos(m), pl = WC.player(m.pid), pp = proj(q.x, q.y, 0), pb = proj(q.b.x, q.b.y, 0);
    const s = Math.min(pp.s, M.zoom * 1.6);
    ctx.strokeStyle = pl ? pl.color : '#333'; ctx.lineWidth = Math.max(2.5, 6 * s);
    ctx.setLineDash([Math.max(4, 9 * s), Math.max(3, 6 * s)]); ctx.beginPath(); ctx.moveTo(pp.x, pp.y); ctx.lineTo(pb.x, pb.y); ctx.stroke(); ctx.setLineDash([]);
  }
  function drawMarchToken(m) {
    const ctx = M.ctx, q = marchPos(m), pl = WC.player(m.pid), pp = proj(q.x, q.y, 0), r = Math.max(9, 13 * Math.min(pp.s, M.zoom * 1.6));
    ctx.fillStyle = pl ? pl.color : '#333'; ctx.strokeStyle = '#fff3d6'; ctx.lineWidth = 2;
    ctx.beginPath(); ctx.arc(pp.x, pp.y - r - 2, r, 0, 6.2832); ctx.fill(); ctx.stroke();
    ctx.fillStyle = '#fff3d6'; ctx.font = 'bold ' + r + 'px ' + FONT; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.fillText('军', pp.x, pp.y - r - 1.5);
    const fs = Math.max(10, r * 0.85), txt = WC.fmt(m.troops) + ' · ' + Math.max(0, Math.ceil(m.arrive - WC.now() / 1000)) + '秒';
    ctx.font = fs + 'px ' + FONT; ctx.textBaseline = 'bottom'; ctx.lineWidth = 3; ctx.strokeStyle = 'rgba(243,232,207,.92)'; ctx.strokeText(txt, pp.x, pp.y - r * 2 - 3); ctx.fillStyle = '#2b2622'; ctx.fillText(txt, pp.x, pp.y - r * 2 - 3);
  }
  const WAVES = [[2200, 200], [2260, 520], [2140, 700], [2050, 900], [2120, 1100], [2180, 1350], [2090, 1500], [2140, 1700], [1900, 1900], [1650, 1930], [1400, 1950], [1150, 1965], [900, 1975], [2320, 900], [2300, 1500], [2000, 1780]];
  const OUT = [[120, 300], [700, 2150], [1500, 2200], [200, 1600], [2400, 400], [1300, 2300], [2300, 2000], [500, 200], [100, 900]];

  function draw(now) {
    const ctx = M.ctx, W = M.W, H = M.H, st = S.state;
    ctx.setTransform(M.dpr, 0, 0, M.dpr, 0, 0);
    drawGround();
    // 山脉先画（含图外装饰山），栈道压在山之上，城池再压在栈道之上
    const mounts = M.mounts.map((m) => [m.y, m]).concat(OUT.map((o) => [o[1], { x: o[0], y: o[1], w: 90, h: 60 }]));
    mounts.sort((a, b) => a[0] - b[0]);
    for (const m of mounts) drawMount(m[1]);
    drawEdges();
    const ms = st && st.marches ? st.marches : [];
    for (const m of ms) drawMarchPath(m);
    const list = [];
    for (const c of S.map.cities) list.push([c.y, 1, c]);
    for (const m of ms) list.push([marchPos(m).y + 6, 2, m]);
    list.sort((a, b) => a[0] - b[0]);
    for (const it of list) {
      if (it[1] === 1) drawCity(it[2], now);
      else drawMarchToken(it[2]);
    }
    drawLabels();
    updateBanner(ms);
  }
  function updateBanner(ms) {
    const el = document.getElementById('map-banner');
    let txt = '';
    if (S.state && S.state.me) {
      const mine = ms.filter((m) => m.pid === S.state.me.id);
      if (mine.length) txt = mine.map((m) => `${(S.cityById[m.to] || {}).name || ''} · ${Math.max(0, Math.ceil(m.arrive - WC.now() / 1000))} 秒后抵达`).join('　');
      else if (S.state.room.status === 'finished') { const w = WC.player(S.state.room.winner); txt = (w ? w.name : '群雄') + ' 一统天下'; }
    }
    if (txt !== M.banner) { M.banner = txt; el.textContent = txt; el.classList.toggle('hidden', !txt); }
  }

  /* —— 相机与交互 —— */
  function pick(sx, sy) {
    let best = 0, bd = 1e9;
    for (const c of S.map.cities) {
      const p = proj(c.x, c.y, CH[c.tier] * 0.45);
      const r = Math.max(18, CW[c.tier] * p.s * 0.8), d = Math.hypot(p.x - sx, p.y - sy);
      if (d < r && d < bd) { bd = d; best = c.id; }
    }
    return best;
  }
  function zoomAt(sx, sy, f) {
    const w = unproj(sx, sy); if (!w) return;
    M.zoom = clamp(M.zoom * f, M.minZoom, 3); M.tween = null;
    const u = (sy - M.H / 2) / (M.tilt * M.zoom * D); if (u <= -0.97) return;
    const t = (u * D) / (1 + u), sc = (M.zoom * D) / (D - t);
    M.cx = w.x - (sx - M.W / 2) / sc; M.cy = w.y - t;
    clampCam(); M.dirty = true;
  }
  function panBy(dx, dy) { M.cx -= dx / M.zoom; M.cy -= dy / (M.zoom * M.tilt); clampCam(); M.dirty = true; M.tween = null; }
  function pinchState() {
    const a = Array.from(M.pts.values());
    return { d: Math.hypot(a[0].x - a[1].x, a[0].y - a[1].y) || 1, cx: (a[0].x + a[1].x) / 2, cy: (a[0].y + a[1].y) / 2 };
  }
  function local(e) { const r = M.canvas.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; }
  function bind() {
    const cv = M.canvas;
    cv.addEventListener('pointerdown', (e) => {
      cv.setPointerCapture(e.pointerId);
      const p = local(e);
      M.pts.set(e.pointerId, p);
      if (M.pts.size === 1) { M.moved = false; M.start = p; } else { M.moved = true; M.pinch = pinchState(); }
    });
    cv.addEventListener('pointermove', (e) => {
      const p = local(e), cur = M.pts.get(e.pointerId);
      if (!cur) { cv.style.cursor = pick(p.x, p.y) ? 'pointer' : 'grab'; return; }
      if (M.pts.size === 1) {
        if (!M.moved && Math.hypot(p.x - M.start.x, p.y - M.start.y) < 6) return;
        M.moved = true; panBy(p.x - cur.x, p.y - cur.y);
      } else if (M.pts.size === 2) {
        cur.x = p.x; cur.y = p.y;
        const s = pinchState();
        panBy(s.cx - M.pinch.cx, s.cy - M.pinch.cy);
        zoomAt(s.cx, s.cy, s.d / M.pinch.d);
        M.pinch = s;
      }
      cur.x = p.x; cur.y = p.y;
    });
    const up = (e) => {
      const had = M.pts.has(e.pointerId), single = M.pts.size === 1;
      M.pts.delete(e.pointerId);
      if (M.pts.size < 2) M.pinch = null;
      if (had && single && !M.moved && e.type === 'pointerup' && e.button !== 2) { const p = local(e), id = pick(p.x, p.y); if (id) WC.selectCity(id); }
    };
    cv.addEventListener('pointerup', up);
    cv.addEventListener('pointercancel', up);
    cv.addEventListener('wheel', (e) => { e.preventDefault(); const p = local(e); zoomAt(p.x, p.y, Math.exp(-e.deltaY * 0.0015)); }, { passive: false });
    cv.addEventListener('contextmenu', (e) => e.preventDefault());
  }
  let last = 0;
  function loop(ts) {
    requestAnimationFrame(loop);
    if (!S.map) return;
    if (M.tween) {
      const t = M.tween, k = clamp((ts - t.t0) / t.dur, 0, 1), e = 1 - Math.pow(1 - k, 3);
      M.cx = t.x0 + (t.x1 - t.x0) * e; M.cy = t.y0 + (t.y1 - t.y0) * e; M.zoom = t.z0 * Math.pow(t.z1 / t.z0, e);
      if (k >= 1) M.tween = null;
      M.dirty = true;
    }
    const ms = S.state && S.state.marches ? S.state.marches.length : 0, gap = ms ? 33 : 90;
    if (!M.dirty && ts - last < gap) return;
    if (!M.dirty && !ms && !S.selCity) return;
    last = ts; M.dirty = false;
    draw(ts);
  }
  M.init = (cv) => {
    if (M.canvas) { M.resize(); return; }
    M.canvas = cv; M.ctx = cv.getContext('2d');
    buildMounts(); bind(); M.resize();
    requestAnimationFrame(loop);
  };
  M.resize = () => {
    const r = M.canvas.getBoundingClientRect();
    M.dpr = Math.min(window.devicePixelRatio || 1, 2);
    M.W = r.width; M.H = r.height;
    M.canvas.width = Math.round(r.width * M.dpr); M.canvas.height = Math.round(r.height * M.dpr);
    M.minZoom = Math.min(0.5, Math.max(0.16, Math.min(M.W / S.map.world.w, M.H / (S.map.world.h * M.tilt))));
    M.zoom = clamp(M.zoom, M.minZoom, 3);
    M.dirty = true;
  };
  M.defaultZoom = () => clamp(Math.min(M.W, M.H * 1.1) / 700, 0.42, 0.75);
  M.focusCity = (id, instant) => {
    const c = S.cityById[id]; if (!c) return;
    const z = Math.max(M.zoom, M.defaultZoom()), x1 = c.x, y1 = c.y - 30;
    if (instant) { M.cx = x1; M.cy = y1; M.zoom = z; clampCam(); M.dirty = true; return; }
    M.tween = { x0: M.cx, y0: M.cy, z0: M.zoom, x1, y1, z1: z, t0: performance.now(), dur: 450 };
  };
  M.zoomBy = (f) => zoomAt(M.W / 2, M.H / 2, f);
})();
